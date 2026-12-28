package maven

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
		want string
	}{
		{
			name: "maven central by default",
			spec: Spec{GroupID: "org.jenkins-ci.main", ArtifactID: "jenkins-war"},
			want: "pkg:maven/org.jenkins-ci.main/jenkins-war",
		},
		{
			name: "maven central set as repository",
			spec: Spec{GroupID: "junit", ArtifactID: "junit", Repository: "https://repo.maven.apache.org/maven2"},
			want: "pkg:maven/junit/junit",
		},
		{
			name: "custom repository",
			spec: Spec{GroupID: "org.jenkins-ci.main", ArtifactID: "jenkins-war", Repository: "repo.jenkins-ci.org/releases/"},
			want: "pkg:maven/org.jenkins-ci.main/jenkins-war?repository_url=https:%2F%2Frepo.jenkins-ci.org%2Freleases",
		},
		{
			name: "deprecated url prefixed to repository",
			spec: Spec{GroupID: "org.jenkins-ci.main", ArtifactID: "jenkins-war", URL: "https://repo.jenkins-ci.org", Repository: "releases"},
			want: "pkg:maven/org.jenkins-ci.main/jenkins-war?repository_url=https:%2F%2Frepo.jenkins-ci.org%2Freleases",
		},
		{
			name: "custom repository with a query, which may select another feed",
			spec: Spec{GroupID: "org.jenkins-ci.main", ArtifactID: "jenkins-war", Repository: "https://repo.jenkins-ci.org/releases?feed=staging"},
			want: "",
		},
		{
			name: "maven central with a query, which may select another feed",
			spec: Spec{GroupID: "junit", ArtifactID: "junit", Repositories: []string{"https://repo1.maven.org/maven2/?feed=staging"}},
			want: "",
		},
		{
			name: "repositories naming only maven central",
			spec: Spec{GroupID: "junit", ArtifactID: "junit", Repositories: []string{"https://repo1.maven.org/maven2/"}},
			want: "pkg:maven/junit/junit",
		},
		{
			name: "repositories naming one private repository, maven central queried after it",
			spec: Spec{GroupID: "com.acme", ArtifactID: "internal-lib", Repositories: []string{"https://bot:s3cr3t@nexus.acme.corp/repository/releases/"}},
			want: "",
		},
		{
			name: "repositories naming one private repository before maven central",
			spec: Spec{GroupID: "com.acme", ArtifactID: "internal-lib", Repositories: []string{"https://nexus.acme.corp/repository/releases", "https://repo.maven.apache.org/maven2"}},
			want: "",
		},
		{
			name: "repositories naming maven central before a private repository",
			spec: Spec{GroupID: "com.acme", ArtifactID: "internal-lib", Repositories: []string{"https://repo1.maven.org/maven2", "https://nexus.acme.corp/repository/releases"}},
			want: "",
		},
		{
			name: "repositories naming several private repositories",
			spec: Spec{GroupID: "com.acme", ArtifactID: "internal-lib", Repositories: []string{"https://nexus.acme.corp/repository/releases", "https://repo.jenkins-ci.org/releases"}},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := New(tt.spec)
			require.NoError(t, err)

			got, err := m.Purl()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPurlLocalRepository checks that a local Maven repository, which Sanitize gives
// "https://" in front, never publishes its path.
func TestPurlLocalRepository(t *testing.T) {
	for _, spec := range []Spec{
		{GroupID: "org.example", ArtifactID: "lib", Repository: "file:///home/alice/.m2/repository"},
		{GroupID: "org.example", ArtifactID: "lib", Repositories: []string{"file:///home/alice/.m2/repository"}},
	} {
		m, err := New(spec)
		require.NoError(t, err)

		got, err := m.Purl()
		assert.NotContains(t, got, "alice")
		if err == nil {
			assert.Empty(t, got)
		}
	}
}
