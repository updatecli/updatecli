package maven

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
)

// fakeChangelogRepository serves the pom files of org.example:lib and counts
// their requests. poms maps a version to its pom content and files maps any
// other path, such as a parent pom file, to its content; anything else
// answers 404.
type fakeChangelogRepository struct {
	poms      map[string]string
	files     map[string]string
	requested []string
}

func (f *fakeChangelogRepository) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requested = append(f.requested, r.URL.Path)

	for version, pom := range f.poms {
		if r.URL.Path == fmt.Sprintf("/org/example/lib/%s/lib-%s.pom", version, version) {
			_, _ = w.Write([]byte(pom))
			return
		}
	}

	if content, ok := f.files[r.URL.Path]; ok {
		_, _ = w.Write([]byte(content))
		return
	}

	w.WriteHeader(http.StatusNotFound)
}

// newChangelogTestMaven returns a maven resource looking up the artifact
// org.example:lib on the fake repository.
func newChangelogTestMaven(t *testing.T, repository *fakeChangelogRepository) *Maven {
	t.Helper()

	server := httptest.NewServer(repository)
	t.Cleanup(server.Close)

	m, err := New(Spec{
		Repository: server.URL,
		GroupID:    "org.example",
		ArtifactID: "lib",
	})
	require.NoError(t, err)

	return m
}

// pomWithSCM returns a minimal pom file declaring the given scm urls.
func pomWithSCM(scmURL, connection, developerConnection string) string {
	pom := `<?xml version="1.0" encoding="UTF-8"?>
<project>
  <groupId>org.example</groupId>
  <artifactId>lib</artifactId>
  <version>1.2.0</version>
  <scm>
`
	if scmURL != "" {
		pom += fmt.Sprintf("    <url>%s</url>\n", scmURL)
	}
	if connection != "" {
		pom += fmt.Sprintf("    <connection>%s</connection>\n", connection)
	}
	if developerConnection != "" {
		pom += fmt.Sprintf("    <developerConnection>%s</developerConnection>\n", developerConnection)
	}

	return pom + "  </scm>\n</project>\n"
}

func TestChangelogNoSourceControlURL(t *testing.T) {
	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": `<?xml version="1.0" encoding="UTF-8"?>
<project><groupId>org.example</groupId><artifactId>lib</artifactId></project>
`,
		},
	}
	m := newChangelogTestMaven(t, repository)

	changelogs := m.Changelog("1.1.0", "1.2.0")

	assert.Nil(t, changelogs)
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, repository.requested)
}

func TestChangelogMissingPOM(t *testing.T) {
	// The repository answers 404 for every version, as when the artifact was
	// never published there.
	repository := &fakeChangelogRepository{poms: map[string]string{}}
	m := newChangelogTestMaven(t, repository)

	changelogs := m.Changelog("1.1.0", "1.2.0")

	assert.Nil(t, changelogs)
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, repository.requested)
}

func TestChangelogUnsupportedForge(t *testing.T) {
	// GitLab and Bitbucket have no release lookup here, so no changelog is
	// returned rather than an empty entry pointing nowhere.
	for _, scmURL := range []string{
		"https://gitlab.com/owner/repo",
		"https://github.com/owner",
		"https://bitbucket.org/owner/repo",
	} {
		t.Run(scmURL, func(t *testing.T) {
			repository := &fakeChangelogRepository{
				poms: map[string]string{"1.2.0": pomWithSCM(scmURL, "", "")},
			}
			m := newChangelogTestMaven(t, repository)

			assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
		})
	}
}

func TestChangelogUsesTargetVersionPOM(t *testing.T) {
	// The pom file of the version being upgraded to is the one looked up: an
	// older release may not declare the source control url yet.
	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.1.0": pomWithSCM("https://gitlab.com/owner/repo", "", ""),
			"1.2.0": pomWithSCM("https://gitlab.com/owner/repo", "", ""),
		},
	}
	m := newChangelogTestMaven(t, repository)

	assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, repository.requested)
}

func TestChangelogFallsBackToTheSourceVersion(t *testing.T) {
	// Without "to", the pom file of "from" is the only one that can be read.
	repository := &fakeChangelogRepository{
		poms: map[string]string{"1.2.0": pomWithSCM("https://gitlab.com/owner/repo", "", "")},
	}
	m := newChangelogTestMaven(t, repository)

	assert.Nil(t, m.Changelog("1.2.0", ""))
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, repository.requested)
}

func TestChangelogFallsBackToGitConnections(t *testing.T) {
	// A pom file may declare only a git connection, without a web url.
	tests := []struct {
		name                string
		connection          string
		developerConnection string
	}{
		{name: "connection", connection: "scm:git:git://gitlab.com/owner/repo.git"},
		{name: "developer connection", developerConnection: "scm:git:ssh://git@gitlab.com/owner/repo.git"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakeChangelogRepository{
				poms: map[string]string{
					"1.2.0": pomWithSCM("", tt.connection, tt.developerConnection),
				},
			}
			m := newChangelogTestMaven(t, repository)

			// The forge is unsupported, so the lookup stops there, but the
			// pom file must have been read rather than skipped.
			assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
			assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, repository.requested)
		})
	}
}

// stubGitHubReleases replaces the GitHub release lookup for one test.
func stubGitHubReleases(t *testing.T, releases result.Changelogs, err error) *[]string {
	t.Helper()

	var calls []string
	previous := searchGitHubReleases
	searchGitHubReleases = func(owner, repository, from, to string) (result.Changelogs, error) {
		calls = append(calls, fmt.Sprintf("%s/%s %s..%s", owner, repository, from, to))
		return releases, err
	}
	t.Cleanup(func() { searchGitHubReleases = previous })

	return &calls
}

func TestChangelogReturnsGitHubReleases(t *testing.T) {
	calls := stubGitHubReleases(t, result.Changelogs{
		{Title: "v1.2.0", Body: "Second"},
	}, nil)

	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithSCM("https://github.com/owner/repo", "", ""),
		},
	}
	m := newChangelogTestMaven(t, repository)

	changelogs := m.Changelog("1.1.0", "1.2.0")
	require.NotNil(t, changelogs)
	assert.Equal(t, "v1.2.0", (*changelogs)[0].Title)
	assert.Equal(t, []string{"owner/repo 1.1.0..1.2.0"}, *calls)
}

func TestChangelogGitConnectionIsUsed(t *testing.T) {
	// Maven projects regularly only declare a git connection, without a web
	// url, and connect over ssh.
	calls := stubGitHubReleases(t, result.Changelogs{{Title: "1.2.0"}}, nil)

	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithSCM("", "", "scm:git:git@github.com:owner/repo.git"),
		},
	}
	m := newChangelogTestMaven(t, repository)

	changelogs := m.Changelog("1.1.0", "1.2.0")
	require.NotNil(t, changelogs)
	assert.Equal(t, []string{"owner/repo 1.1.0..1.2.0"}, *calls)
}

func TestChangelogNoReleaseFromGitHub(t *testing.T) {
	// A repository whose release tags don't match the artifact versions
	// returns nothing rather than an empty changelog.
	stubGitHubReleases(t, nil, nil)

	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithSCM("https://github.com/owner/repo", "", ""),
		},
	}
	m := newChangelogTestMaven(t, repository)

	assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
}

func TestChangelogGitHubLookupError(t *testing.T) {
	// A failing lookup, such as a rate limit, is logged and returns nothing.
	calls := stubGitHubReleases(t, nil, errors.New("rate limit"))

	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithSCM("https://github.com/owner/repo", "", ""),
		},
	}
	m := newChangelogTestMaven(t, repository)

	assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
	assert.Equal(t, []string{"owner/repo 1.1.0..1.2.0"}, *calls)
}

func TestNormalizeVCSURL(t *testing.T) {
	tests := []struct {
		name     string
		rawURL   string
		expected string
		wantErr  bool
	}{
		{
			name:     "https url",
			rawURL:   "https://github.com/FasterXML/jackson-databind",
			expected: "https://github.com/FasterXML/jackson-databind",
		},
		{
			name:     "https url with .git suffix",
			rawURL:   "https://github.com/FasterXML/jackson-databind.git",
			expected: "https://github.com/FasterXML/jackson-databind",
		},
		{
			name:     "http url is upgraded",
			rawURL:   "http://github.com/owner/repo",
			expected: "https://github.com/owner/repo",
		},
		{
			name:     "scm prefixed git protocol",
			rawURL:   "scm:git:git://github.com/spring-projects/spring-framework",
			expected: "https://github.com/spring-projects/spring-framework",
		},
		{
			name:     "scm prefixed ssh url",
			rawURL:   "scm:git:ssh://git@github.com/owner/repo.git",
			expected: "https://github.com/owner/repo",
		},
		{
			name:     "scp-like syntax",
			rawURL:   "scm:git:git@github.com:FasterXML/jackson-databind.git",
			expected: "https://github.com/FasterXML/jackson-databind",
		},
		{
			name:     "git+https prefix",
			rawURL:   "git+https://github.com/owner/repo.git",
			expected: "https://github.com/owner/repo",
		},
		{
			name:     "credentials are dropped",
			rawURL:   "https://user:password@github.com/owner/repo",
			expected: "https://github.com/owner/repo",
		},
		{
			name:     "query and fragment are dropped",
			rawURL:   "https://github.com/owner/repo?tab=readme#top",
			expected: "https://github.com/owner/repo",
		},
		{
			name:     "trailing slash is kept out of the repository name",
			rawURL:   "https://github.com/owner/repo/",
			expected: "https://github.com/owner/repo",
		},
		{
			name:    "unsupported scheme",
			rawURL:  "svn://example.com/owner/repo",
			wantErr: true,
		},
		{
			name:    "no host",
			rawURL:  "owner/repo",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeVCSURL(tt.rawURL)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestDecodePOMNonUTF8Charset(t *testing.T) {
	// pom files are regularly declared as ISO-8859-1, which must decode rather
	// than fail.
	pom := `<?xml version="1.0" encoding="ISO-8859-1"?>
<project><scm><url>https://github.com/owner/repo</url></scm></project>
`

	var decoded project
	require.NoError(t, decodePOM(pom, &decoded))
	assert.Equal(t, "https://github.com/owner/repo", decoded.scmURL())
}

func TestSCMURLPreference(t *testing.T) {
	tests := []struct {
		name     string
		pom      project
		expected string
	}{
		{
			name: "url is preferred",
			pom: func() project {
				var p project
				p.SCM.URL = "https://github.com/owner/repo"
				p.SCM.Connection = "scm:git:git://github.com/owner/repo.git"
				return p
			}(),
			expected: "https://github.com/owner/repo",
		},
		{
			name: "connection is used without url",
			pom: func() project {
				var p project
				p.SCM.Connection = "scm:git:git://github.com/owner/repo.git"
				p.SCM.DeveloperConnection = "scm:git:git@github.com:owner/repo.git"
				return p
			}(),
			expected: "scm:git:git://github.com/owner/repo.git",
		},
		{
			name: "developer connection is the last resort",
			pom: func() project {
				var p project
				p.SCM.DeveloperConnection = "scm:git:git@github.com:owner/repo.git"
				return p
			}(),
			expected: "scm:git:git@github.com:owner/repo.git",
		},
		{
			name:     "empty scm",
			pom:      project{},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.pom.scmURL())
		})
	}
}

// TestChangelogSecondRepository checks a version published on only one of the
// configured repositories is still read, since the first one answers 404.
func TestChangelogSecondRepository(t *testing.T) {
	first := &fakeChangelogRepository{poms: map[string]string{}}
	firstServer := httptest.NewServer(first)
	t.Cleanup(firstServer.Close)

	second := &fakeChangelogRepository{
		poms: map[string]string{"1.2.0": pomWithSCM("https://gitlab.com/owner/repo", "", "")},
	}
	secondServer := httptest.NewServer(second)
	t.Cleanup(secondServer.Close)

	m, err := New(Spec{
		Repositories: []string{firstServer.URL, secondServer.URL},
		GroupID:      "org.example",
		ArtifactID:   "lib",
	})
	require.NoError(t, err)

	// The forge is unsupported, but the second repository's pom file must be
	// the one read, since the first one doesn't have that version.
	assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, first.requested)
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, second.requested)
}

// TestChangelogRepositoryFailure checks a repository answering an error other
// than "not found" is reported, rather than read as a version without a source
// control url.
func TestChangelogRepositoryFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	m, err := New(Spec{
		Repository: server.URL,
		GroupID:    "org.example",
		ArtifactID: "lib",
	})
	require.NoError(t, err)

	assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
}

// TestChangelogStalledBodyFallsBackToSecondRepository checks a repository that
// sends HTTP 200 headers and stalls the body times out instead of blocking the
// fallback to the remaining repositories.
func TestChangelogStalledBodyFallsBackToSecondRepository(t *testing.T) {
	previousTimeout := pomFetchTimeout
	pomFetchTimeout = 50 * time.Millisecond
	t.Cleanup(func() { pomFetchTimeout = previousTimeout })

	stop := make(chan struct{})
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	t.Cleanup(func() {
		close(stop)
		stalled.Close()
	})

	second := &fakeChangelogRepository{
		poms: map[string]string{"1.2.0": pomWithSCM("https://github.com/owner/repo", "", "")},
	}
	secondServer := httptest.NewServer(second)
	t.Cleanup(secondServer.Close)

	calls := stubGitHubReleases(t, result.Changelogs{{Title: "v1.2.0", Body: "Fallback notes"}}, nil)

	m, err := New(Spec{
		Repositories: []string{stalled.URL, secondServer.URL},
		GroupID:      "org.example",
		ArtifactID:   "lib",
	})
	require.NoError(t, err)

	changelogs := m.Changelog("1.1.0", "1.2.0")
	require.NotNil(t, changelogs)
	assert.Equal(t, result.Changelogs{{Title: "v1.2.0", Body: "Fallback notes"}}, *changelogs)
	assert.Equal(t, []string{"owner/repo 1.1.0..1.2.0"}, *calls)
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, second.requested)
}

// pomWithParent returns a minimal pom file inheriting from the given parent and
// declaring the given scm url, if any.
func pomWithParent(groupID, artifactID, version, scmURL string) string {
	pom := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<project>
  <parent>
    <groupId>%s</groupId>
    <artifactId>%s</artifactId>
    <version>%s</version>
  </parent>
  <artifactId>lib</artifactId>
`, groupID, artifactID, version)

	if scmURL != "" {
		pom += fmt.Sprintf("  <scm>\n    <url>%s</url>\n  </scm>\n", scmURL)
	}

	return pom + "</project>\n"
}

// TestChangelogInheritsParentSCM checks a pom file declaring no source control
// url inherits the one of its parent, as multi module projects such as guava
// and netty do.
func TestChangelogInheritsParentSCM(t *testing.T) {
	calls := stubGitHubReleases(t, result.Changelogs{{Title: "v1.2.0"}}, nil)

	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithParent("org.example", "lib-parent", "1.2.0", ""),
		},
		files: map[string]string{
			"/org/example/lib-parent/1.2.0/lib-parent-1.2.0.pom": pomWithSCM("https://github.com/owner/repo", "", ""),
		},
	}
	m := newChangelogTestMaven(t, repository)

	changelogs := m.Changelog("1.1.0", "1.2.0")
	require.NotNil(t, changelogs)
	assert.Equal(t, []string{"owner/repo 1.1.0..1.2.0"}, *calls)
	assert.Equal(t, []string{
		"/org/example/lib/1.2.0/lib-1.2.0.pom",
		"/org/example/lib-parent/1.2.0/lib-parent-1.2.0.pom",
	}, repository.requested)
}

// TestChangelogInheritsGrandparentSCM checks the lookup goes up the parent
// chain until a pom file declares a url, as slf4j-api does through
// slf4j-parent and slf4j-bom.
func TestChangelogInheritsGrandparentSCM(t *testing.T) {
	calls := stubGitHubReleases(t, result.Changelogs{{Title: "v1.2.0"}}, nil)

	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithParent("org.example", "lib-parent", "1.2.0", ""),
		},
		files: map[string]string{
			"/org/example/lib-parent/1.2.0/lib-parent-1.2.0.pom": pomWithParent("org.example", "lib-bom", "1.2.0", ""),
			"/org/example/lib-bom/1.2.0/lib-bom-1.2.0.pom":       pomWithSCM("https://github.com/owner/repo", "", ""),
		},
	}
	m := newChangelogTestMaven(t, repository)

	require.NotNil(t, m.Changelog("1.1.0", "1.2.0"))
	assert.Equal(t, []string{"owner/repo 1.1.0..1.2.0"}, *calls)
}

// TestChangelogIgnoresParentFromAnotherGroup checks a shared parent from
// another project, such as spring-boot-starter-parent, isn't read: its
// repository's releases would be shown as the artifact's own.
func TestChangelogIgnoresParentFromAnotherGroup(t *testing.T) {
	tests := []struct {
		name  string
		poms  map[string]string
		files map[string]string
	}{
		{
			name: "parent",
			poms: map[string]string{
				"1.2.0": pomWithParent("org.springframework.boot", "spring-boot-starter-parent", "3.2.0", ""),
			},
			files: map[string]string{
				"/org/springframework/boot/spring-boot-starter-parent/3.2.0/spring-boot-starter-parent-3.2.0.pom": pomWithSCM("https://github.com/spring-projects/spring-boot", "", ""),
			},
		},
		{
			name: "grandparent",
			poms: map[string]string{
				"1.2.0": pomWithParent("org.example", "lib-parent", "1.2.0", ""),
			},
			files: map[string]string{
				"/org/example/lib-parent/1.2.0/lib-parent-1.2.0.pom": pomWithParent("org.apache", "apache", "33", ""),
				"/org/apache/apache/33/apache-33.pom":                pomWithSCM("https://github.com/apache/maven-apache-parent", "", ""),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubGitHubReleases(t, result.Changelogs{{Title: "v1.2.0"}}, nil)

			repository := &fakeChangelogRepository{poms: tt.poms, files: tt.files}
			m := newChangelogTestMaven(t, repository)

			assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
			assert.Empty(t, *calls)
			for _, requested := range repository.requested {
				assert.Contains(t, requested, "/org/example/")
			}
		})
	}
}

// TestChangelogOwnSCMWinsOverParent checks the parent pom file isn't read when
// the artifact declares its own source control url.
func TestChangelogOwnSCMWinsOverParent(t *testing.T) {
	calls := stubGitHubReleases(t, result.Changelogs{{Title: "v1.2.0"}}, nil)

	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithParent("org.example", "lib-parent", "1.2.0", "https://github.com/owner/repo"),
		},
	}
	m := newChangelogTestMaven(t, repository)

	require.NotNil(t, m.Changelog("1.1.0", "1.2.0"))
	assert.Equal(t, []string{"owner/repo 1.1.0..1.2.0"}, *calls)
	assert.Equal(t, []string{"/org/example/lib/1.2.0/lib-1.2.0.pom"}, repository.requested)
}

// TestChangelogMissingParent checks a parent pom file missing from the
// repository, or one using an unresolved property as version, returns no
// changelog.
func TestChangelogMissingParent(t *testing.T) {
	for _, version := range []string{"1.2.0", "${revision}"} {
		t.Run(version, func(t *testing.T) {
			repository := &fakeChangelogRepository{
				poms: map[string]string{
					"1.2.0": pomWithParent("org.example", "lib-parent", version, ""),
				},
			}
			m := newChangelogTestMaven(t, repository)

			assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
			assert.Len(t, repository.requested, 2)
		})
	}
}

// TestChangelogParentLoopEnds checks a parent chain that loops stops after
// maxParentDepth parent pom files.
func TestChangelogParentLoopEnds(t *testing.T) {
	repository := &fakeChangelogRepository{
		poms: map[string]string{
			"1.2.0": pomWithParent("org.example", "lib-parent", "1.2.0", ""),
		},
		files: map[string]string{
			"/org/example/lib-parent/1.2.0/lib-parent-1.2.0.pom": pomWithParent("org.example", "lib-parent", "1.2.0", ""),
		},
	}
	m := newChangelogTestMaven(t, repository)

	assert.Nil(t, m.Changelog("1.1.0", "1.2.0"))
	assert.Len(t, repository.requested, 1+maxParentDepth)
}

// TestParentPOMURLKeepsRepositoryPath checks the parent pom file is looked up
// under the repository path, such as /maven2 on Maven Central.
func TestParentPOMURLKeepsRepositoryPath(t *testing.T) {
	m, err := New(Spec{
		Repository: "https://user:secret@repo.example.com/maven2",
		GroupID:    "org.example",
		ArtifactID: "lib",
	})
	require.NoError(t, err)

	got, err := m.parentPOMURL(m.metadataHandlers[0].GetMetadataURL(), parent{
		GroupID:    "com.google.guava",
		ArtifactID: "guava-parent",
		Version:    "33.4.0-jre",
	})
	require.NoError(t, err)
	assert.Equal(t,
		"https://user:secret@repo.example.com/maven2/com/google/guava/guava-parent/33.4.0-jre/guava-parent-33.4.0-jre.pom",
		got)
}
