package jenkins

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/plugins/resources/maven"
)

func TestPurl(t *testing.T) {
	for _, release := range []string{STABLE, WEEKLY} {
		t.Run(release, func(t *testing.T) {
			j, err := New(Spec{Release: release})
			require.NoError(t, err)

			got, err := j.Purl()
			require.NoError(t, err)
			assert.Equal(t, "pkg:maven/org.jenkins-ci.main/jenkins-war?repository_url=https:%2F%2Frepo.jenkins-ci.org%2Freleases", got)
		})
	}
}

// TestPurlMatchesMaven checks that the jenkins and maven resources report the same
// identity for Jenkins core.
func TestPurlMatchesMaven(t *testing.T) {
	j, err := New(Spec{Release: STABLE})
	require.NoError(t, err)
	jenkinsPurl, err := j.Purl()
	require.NoError(t, err)

	m, err := maven.New(maven.Spec{
		Repository: "https://repo.jenkins-ci.org/releases/",
		GroupID:    "org.jenkins-ci.main",
		ArtifactID: "jenkins-war",
	})
	require.NoError(t, err)
	mavenPurl, err := m.Purl()
	require.NoError(t, err)

	assert.Equal(t, mavenPurl, jenkinsPurl)
}
