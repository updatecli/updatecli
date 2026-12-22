package purl

import (
	"net"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuild(t *testing.T) {
	tests := []struct {
		name       string
		purlType   string
		namespace  string
		pkg        string
		qualifiers map[string]string
		want       string
		wantErr    bool
	}{
		{
			name:     "npm scoped package",
			purlType: "npm", namespace: "@updatecli", pkg: "website",
			want: "pkg:npm/%40updatecli/website",
		},
		{
			name:     "pypi name is normalized",
			purlType: "pypi", pkg: "Django_Rest_Framework",
			want: "pkg:pypi/django-rest-framework",
		},
		{
			name:     "github owner and repository are lower-cased",
			purlType: "github", namespace: "Updatecli", pkg: "Updatecli",
			want: "pkg:github/updatecli/updatecli",
		},
		{
			name:     "qualifiers are sorted and empty ones dropped",
			purlType: "generic", pkg: "temurin",
			qualifiers: map[string]string{"b": "2", "a": "1", "empty": ""},
			want:       "pkg:generic/temurin?a=1&b=2",
		},
		{
			name:     "missing name",
			purlType: "npm",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Build(tt.purlType, tt.namespace, tt.pkg, tt.qualifiers)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCanonical(t *testing.T) {
	tests := []struct {
		name    string
		purl    string
		want    string
		wantErr error
	}{
		{name: "already canonical", purl: "pkg:golang/stdlib", want: "pkg:golang/stdlib"},
		{name: "qualifiers are sorted", purl: "pkg:maven/g/a?type=jar&classifier=sources", want: "pkg:maven/g/a?classifier=sources&type=jar"},
		{name: "unknown qualifier refused", purl: "pkg:generic/x?b=2&a=1", wantErr: assert.AnError},
		{name: "type is lower-cased", purl: "pkg:GitHub/Updatecli/Updatecli", want: "pkg:github/updatecli/updatecli"},
		{
			name: "credentials removed from repository_url",
			purl: "pkg:helm/x?repository_url=https://user:pass@example.com/charts",
			want: "pkg:helm/x?repository_url=https:%2F%2Fexample.com%2Fcharts",
		},
		{
			// A query may have been split into other qualifiers, so it is refused.
			name:    "encoded query in a url qualifier refused",
			purl:    "pkg:helm/x?repository_url=https://example.com/charts%3Ftoken%3Dabc",
			wantErr: assert.AnError,
		},
		{
			// The parser splits an unencoded query at each "&" into qualifiers of their
			// own, which would then be published, so the purl is refused.
			name:    "unencoded query in a qualifier refused",
			purl:    "pkg:helm/x?repository_url=https://example.com/charts?token=abc",
			wantErr: assert.AnError,
		},
		{
			name: "credentials removed from vcs_url",
			purl: "pkg:generic/app?vcs_url=git%2Bhttps://user:pass@git.example.com/team/app",
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fgit.example.com%2Fteam%2Fapp",
		},
		{
			name: "registry path without scheme kept",
			purl: "pkg:oci/chart?repository_url=ghcr.io/olblak/charts",
			want: "pkg:oci/chart?repository_url=ghcr.io%2Folblak%2Fcharts",
		},
		{
			name: "repository_url host lower-cased and trailing slash removed",
			purl: "pkg:npm/foo?repository_url=https://Registry.Example.com/",
			want: "pkg:npm/foo?repository_url=https:%2F%2Fregistry.example.com",
		},
		{
			name: "repository_url naming the default registry left out",
			purl: "pkg:pypi/django?repository_url=https://pypi.org/",
			want: "pkg:pypi/django",
		},
		{
			name: "docker hub left out",
			purl: "pkg:docker/library/nginx?repository_url=docker.io",
			want: "pkg:docker/library/nginx",
		},
		{
			name:    "credentials in a registry without scheme refused",
			purl:    "pkg:docker/app?repository_url=user:s3cret@Registry.Example.com",
			wantErr: assert.AnError,
		},
		{
			name: "registry without scheme lower-cased",
			purl: "pkg:docker/app?repository_url=Registry.Example.com:5000",
			want: "pkg:docker/app?repository_url=registry.example.com:5000",
		},
		{
			// A fragment may carry a token, so it is refused.
			name:    "vcs_url fragment refused",
			purl:    "pkg:generic/app?vcs_url=git%2Bhttps://git.example.com/team/app%23sub/dir",
			wantErr: assert.AnError,
		},
		{name: "invalid url qualifier", purl: "pkg:npm/foo?repository_url=https://a%zz", wantErr: assert.AnError},
		{name: "version is refused", purl: "pkg:npm/left-pad@1.0.0", wantErr: ErrVersion},
		{name: "not a purl", purl: "golang", wantErr: assert.AnError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Canonical(tt.purl)
			switch tt.wantErr {
			case nil:
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			case assert.AnError:
				require.Error(t, err)
			default:
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

func TestFromRepoURL(t *testing.T) {
	// Every spelling of a repository url must give the same purl.
	sameRepository := []string{
		"https://github.com/golang/go",
		"https://github.com/golang/go.git",
		"https://github.com/golang/go/",
		"http://github.com/golang/go",
		"https://user:token@github.com/golang/go.git",
		"git@github.com:golang/go.git",
		"ssh://git@github.com/golang/go.git",
		"ssh://git@github.com:22/golang/go",
		"git+https://GitHub.com/Golang/Go",
	}

	for _, repoURL := range sameRepository {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.NoError(t, err)
			assert.Equal(t, "pkg:github/golang/go", got)
		})
	}

	tests := []struct {
		name    string
		repoURL string
		want    string
		wantErr bool
	}{
		{
			name:    "gitlab subgroup",
			repoURL: "https://gitlab.com/group/subgroup/project.git",
			want:    "pkg:gitlab/group/subgroup/project",
		},
		{
			name:    "bitbucket cloud",
			repoURL: "https://bitbucket.org/owner/repo",
			want:    "pkg:bitbucket/owner/repo",
		},
		{
			name:    "self-hosted instance",
			repoURL: "https://git.example.com/team/app.git",
			want:    "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fgit.example.com%2Fteam%2Fapp",
		},
		{name: "missing owner", repoURL: "https://github.com/go", wantErr: true},
		{name: "empty", repoURL: "", wantErr: true},
		{name: "not an url", repoURL: "golang", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FromRepoURL(tt.repoURL)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFromRepo(t *testing.T) {
	got, err := FromRepo("", "github.com", "golang", "go")
	require.NoError(t, err)
	assert.Equal(t, "pkg:github/golang/go", got)

	got, err = FromRepo("https://gitea.example.com/", "", "team", "app")
	require.NoError(t, err)
	gitURL, err := FromRepoURL("https://gitea.example.com/team/app.git")
	require.NoError(t, err)
	assert.Equal(t, gitURL, got, "a release and a git tag of the same repository must converge")

	got, err = FromRepo("https://example.com/gitea/", "", "team", "app")
	require.NoError(t, err)
	gitURL, err = FromRepoURL("https://example.com/gitea/team/app.git")
	require.NoError(t, err)
	assert.Equal(t, gitURL, got, "an instance served under a sub-path must keep it")
	assert.Equal(t, "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fexample.com%2Fgitea%2Fteam%2Fapp", got)

	_, err = FromRepo("", "github.com", "", "go")
	require.Error(t, err)
}

func TestRepositoryURL(t *testing.T) {
	tests := []struct {
		name     string
		registry string
		defaults []string
		want     string
	}{
		{name: "empty", registry: "", want: ""},
		{name: "default registry", registry: "https://registry.npmjs.org/", defaults: []string{"https://registry.npmjs.org"}, want: ""},
		{name: "default registry over http", registry: "http://Registry.npmjs.org", defaults: []string{"https://registry.npmjs.org/"}, want: ""},
		{name: "custom registry", registry: "https://user:pass@NPM.example.com/repo/?token=x", defaults: []string{"https://registry.npmjs.org"}, want: "https://npm.example.com/repo"},
		{name: "no scheme", registry: "npm.example.com", want: "https://npm.example.com"},
		{name: "https default port", registry: "https://npm.example.com:443/repo", want: "https://npm.example.com/repo"},
		{name: "http default port", registry: "http://npm.example.com:80/repo", want: "http://npm.example.com/repo"},
		{name: "https port over http", registry: "http://npm.example.com:443/repo", want: "http://npm.example.com:443/repo"},
		{name: "other https port", registry: "https://npm.example.com:8443/repo", want: "https://npm.example.com:8443/repo"},
		{name: "default registry on its default port", registry: "https://registry.npmjs.org:443", defaults: []string{"https://registry.npmjs.org"}, want: ""},
		{name: "ipv6 host on its default port", registry: "https://[2001:db8::1]:443/repo", want: "https://[2001:db8::1]/repo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RepositoryURL(tt.registry, tt.defaults...)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	// A url that cannot be parsed must not be taken for the default registry.
	got, err := RepositoryURL("https://user:p%ss@pypi.internal.example.com", "https://pypi.org")
	require.ErrorIs(t, err, ErrInvalidRepositoryURL)
	assert.Empty(t, got)
	assert.NotContains(t, err.Error(), "p%ss")
}

// TestErrorsHideCredentials checks that a repository url failing to give a purl never
// shows its credentials, as the error is logged and published with the report.
func TestErrorsHideCredentials(t *testing.T) {
	for _, repoURL := range []string{
		"https://oauth2:glpat-secret@gitlab.example.com/repo.git",
		"https://oauth2:glpat-secret@gitlab.example.com/%zz/repo.git",
		"https://oauth2:glpat-secret@/owner/repo.git",
	} {
		t.Run(repoURL, func(t *testing.T) {
			_, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "glpat-secret")
		})
	}

	// Credentials without scheme must not be read as an scp-like url.
	for _, repoURL := range []string{
		"oauth2:glpat-secret@gitlab.example.com/team/app.git",
		"oauth2:glpat-secret@gitlab.example.com:team/app.git",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "glpat-secret")
		})
	}

	_, err := FromRepo("https://oauth2:glpat-secret@/%zz", "", "owner", "repo")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "glpat-secret")
}

// TestCanonicalErrorsHideCredentials checks that an invalid manifest purl is never
// quoted with its secrets, as the error is logged.
func TestCanonicalErrorsHideCredentials(t *testing.T) {
	for _, value := range []string{
		"pkg:npm/foo?repository_url=https://user:s3cr3t@npm.example.com/%zz",
		"https://user:s3cr3t@git.example.com/team/app.git",
		"pkg:npm/foo?repository_url=https://user:s3cr3t@a%zz",
	} {
		t.Run(value, func(t *testing.T) {
			_, err := Canonical(value)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}
}

// TestHiddenCredentialsRefused checks that a token holding an unescaped "/", which
// url.Parse reads as the end of the host, never reaches a purl or an error.
func TestHiddenCredentialsRefused(t *testing.T) {
	for _, repoURL := range []string{
		"https://tok/en123@git.example.com/org/repo",
		"https://user:123/en123@git.example.com/org/repo",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "en123")
		})
	}

	got, err := FromRepo("https://tok/en123@git.example.com", "", "org", "repo")
	require.Error(t, err)
	assert.Empty(t, got)
	assert.NotContains(t, err.Error(), "en123")

	for _, registry := range []string{
		"https://tok/en123@npm.example.com/",
		"https://user:123/en123@npm.example.com/",
	} {
		t.Run(registry, func(t *testing.T) {
			got, err := RepositoryURL(registry, "https://registry.npmjs.org")
			require.ErrorIs(t, err, ErrInvalidRepositoryURL)
			assert.Empty(t, got)
		})
	}
}

func TestBuildRefusesCredentials(t *testing.T) {
	_, err := Build("npm", "", "foo", map[string]string{
		QualifierRepositoryURL: "https://tok/en123@npm.example.com",
	})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "en123")
}

func TestCanonicalDownloadURL(t *testing.T) {
	got, err := Canonical("pkg:generic/tool?download_url=https://user:token@Artifacts.example.com/tool.tgz")
	require.NoError(t, err)
	assert.Equal(t, "pkg:generic/tool?download_url=https:%2F%2Fartifacts.example.com%2Ftool.tgz", got)

	_, err = Canonical("pkg:generic/tool?download_url=https://artifacts.example.com/tool.tgz%3FX-Amz-Signature%3Ds3cr3t")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cr3t")

	_, err = Canonical("pkg:generic/tool?download_url=https://tok/en123@artifacts.example.com/tool.tgz")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "en123")
}

// TestRepositoryURLKeepsPathToken documents a deliberate limit: a token carried in the
// url path, as with Cloudsmith or Gemfury registries, cannot be told from the rest of
// the path, so it is kept. The source "purl" setting is the way around it.
func TestRepositoryURLKeepsPathToken(t *testing.T) {
	got, err := RepositoryURL("https://dl.cloudsmith.io/AbCdEfToken123/org/repo/python/simple/", "https://pypi.org")
	require.NoError(t, err)
	assert.Equal(t, "https://dl.cloudsmith.io/AbCdEfToken123/org/repo/python/simple", got)
}

// TestCredentialsEndingAuthorityEarly checks that a token holding "?" or "#", which
// url.Parse reads as the end of the authority, never reaches a purl or an error.
func TestCredentialsEndingAuthorityEarly(t *testing.T) {
	for _, raw := range []string{
		"https://ghp_ab?cd@charts.example.com/stable",
		"https://ghp_ab#cd@charts.example.com/stable",
		"https://user:1234#cd@charts.example.com/stable",
		"https://user:1234?cd%40charts.example.com/stable",
	} {
		t.Run(raw, func(t *testing.T) {
			got, err := RepositoryURL(raw)
			require.ErrorIs(t, err, ErrInvalidRepositoryURL)
			assert.Empty(t, got)

			got, err = FromRepoURL(raw + "/org/repo")
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "cd")

			got, err = FromRepo(raw, "", "org", "repo")
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "cd")
		})
	}
}

// TestCanonicalRefusesHiddenCredentials checks that a manifest purl never keeps
// credentials in a url qualifier, including the kept fragment of a vcs_url.
func TestCanonicalRefusesHiddenCredentials(t *testing.T) {
	for _, value := range []string{
		"pkg:generic/repo?vcs_url=git%2Bhttps://tok%23s3cr3t%40host/o/r",
		"pkg:generic/repo?vcs_url=git%2Bhttps://host/o/r%23s3cr3t%2540x",
		"pkg:helm/x?repository_url=https://ghp_ab%3Fs3cr3t%40charts.example.com",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}
}

// TestParseErrorsHideTokens checks that url.Parse errors, which quote a piece of the
// url such as the bad port, never reach the purl error.
func TestParseErrorsHideTokens(t *testing.T) {
	for _, repoURL := range []string{
		"https://user:ghp_SECRET/x@github.com/owner/repo",
		"https://user:ghp_SECRET?x@github.com/owner/repo",
		"ssh://user:ghp_SECRET#x@github.com/owner/repo",
		"https://[::1]:ghp_SECRET/owner/repo",
		"https://ghp_SECRET%zz@github.com/owner/repo",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "SECRET")
		})
	}
}

// TestLocalRepositoriesHaveNoPurl checks that a local repository never publishes its
// path.
func TestLocalRepositoriesHaveNoPurl(t *testing.T) {
	for _, repoURL := range []string{
		"C:/Users/alice/src/private-repo",
		"c:/Users/alice/src/private-repo",
		"file://localhost/home/alice/src/repo.git",
		"FILE:///home/alice/src/repo.git",
		"/home/alice/src/repo",
		"./repo",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "alice")
		})
	}
}

// TestCanonicalRefusesCredentialsOutsideQualifiers checks that a manifest purl never
// carries a url or credentials outside its qualifiers, nor shows them in an error.
func TestCanonicalRefusesCredentialsOutsideQualifiers(t *testing.T) {
	for _, value := range []string{
		"pkg:npm/foo&repository_url=https%3A%2F%2Fuser%3As3cr3t%40host",
		"pkg:npm/foo&repository_url=https%3A%2F%2Fuser%3As3cr3t%40host%zz",
		"pkg:generic/user%3As3cr3t%40host/app",
		"pkg:generic/app#https%3A%2F%2Fuser%3As3cr3t%40host",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}

	// An npm scope keeps its "@".
	got, err := Canonical("pkg:npm/%40updatecli/website")
	require.NoError(t, err)
	assert.Equal(t, "pkg:npm/%40updatecli/website", got)
}

// TestCanonicalRound2 covers manifest purls hiding credentials in a split query, in a
// qualifier other than the url ones, or behind a "#" starting the subpath.
func TestCanonicalRound2(t *testing.T) {
	for _, value := range []string{
		"pkg:generic/tool?download_url=https://bucket.s3.amazonaws.com/tool.tgz?X-Amz-Credential=AKIA&X-Amz-Signature=s3cr3t&X-Amz-Security-Token=s3cr3t",
		"pkg:maven/g/a?repository_url=https://nexus/repo?user=bob&password=s3cr3t",
		"pkg:maven/g/a?url=https://bob:s3cr3t@host/repo",
		"pkg:maven/g/a?mirror=s3cr3t%40host",
		"pkg:maven/g/a?repository_url=https://bob:1234#s3cr3t@nexus.example.com/repo",
		"pkg:maven/g/a?repository_url=https://deploytoken#s3cr3t@nexus.example.com/repo",
		"pkg:maven/g/a?repository_url=file:///home/s3cr3t/.m2/repository",
		"pkg:maven/g/a?repository_url=/home/s3cr3t/.m2/repository",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}

	// Ordinary qualifiers are kept.
	got, err := Canonical("pkg:maven/g/a?classifier=sources&type=jar")
	require.NoError(t, err)
	assert.Equal(t, "pkg:maven/g/a?classifier=sources&type=jar", got)
}

// TestLocalRegistriesHaveNoPurl checks that a registry url naming a local path is
// refused rather than published.
func TestLocalRegistriesHaveNoPurl(t *testing.T) {
	for _, registry := range []string{
		"file:///home/alice/cargo-index",
		"/home/alice/cargo-index",
		"C:/Users/alice/cargo-index",
		"FILE:///home/alice/wheels",
	} {
		t.Run(registry, func(t *testing.T) {
			got, err := RepositoryURL(registry)
			require.ErrorIs(t, err, ErrInvalidRepositoryURL)
			assert.Empty(t, got)
		})
	}
}

func TestLoopbackRepositoriesHaveNoPurl(t *testing.T) {
	for _, repoURL := range []string{
		"ssh://[::1]/home/alice/repo",
		"localhost:/home/alice/repo",
		"ssh://127.0.0.1/home/alice/repo",
		"https://LOCALHOST/home/alice/repo",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "alice")
		})
	}

	// A remote IPv6 host keeps its brackets.
	got, err := FromRepoURL("ssh://git@[2001:db8::1]/team/app.git")
	require.NoError(t, err)
	assert.Equal(t, "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2F%5B2001:db8::1%5D%2Fteam%2Fapp", got)
}

// TestRound3 covers the shapes the allowlists refuse: other spellings of the local
// machine, schemes without "//", remote helpers, fragments, split queries, and
// queries in qualifiers that are not urls.
func TestRound3(t *testing.T) {
	for _, repoURL := range []string{
		"ssh://0.0.0.0/home/alice/repo",
		"https://localhost./home/alice/repo",
		"ssh://127.1/home/alice/repo",
		"ssh://[::]/home/alice/repo",
		"ssh://2130706433/home/alice/repo",
		"ssh://0x7f.1/home/alice/repo",
		"ext::ssh -i /home/alice/.ssh/id host/o/r",
		"ext::foo",
		"file:/home/alice/repo",
		"https://host/home/alice\trepo",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "alice")
		})
	}

	for _, registry := range []string{
		"ssh://localhost/home/alice/crates-index",
		"git@localhost:/home/alice/crates-index",
		"../crates-index",
		"file:/home/alice/registry",
		"FILE:/home/alice/registry",
		"unix:/home/alice/registry",
		"localhost/home/alice",
		"https://[::1]/home/alice",
		"https://0.0.0.0/home/alice",
	} {
		t.Run(registry, func(t *testing.T) {
			got, err := RepositoryURL(registry)
			require.ErrorIs(t, err, ErrInvalidRepositoryURL)
			assert.Empty(t, got)
		})
	}

	for _, value := range []string{
		"pkg:generic/foo?download_url=https://host/f%3FX-Amz-Credential=AKIA&X-Amz-Signature=s3cr3t",
		"pkg:generic/foo?repository_url=https://host/x&token=s3cr3t",
		"pkg:generic/foo?vcs_url=git+https://host/repo#access_token=s3cr3t",
		"pkg:generic/foo?vcs_url=git+https://host/repo%23access_token=s3cr3t",
		"pkg:generic/foo?download_url=https://host/f#frag?sig=s3cr3t",
		"pkg:generic/foo?repository_url=file:/home/s3cr3t/registry",
		"pkg:generic/foo?repository_url=localhost/home/s3cr3t",
		"pkg:maven/g/a?classifier=host/path%3Ftoken=s3cr3t",
		"pkg:maven/g/a?classifier=https:%2F%2Fhost%2Fs3cr3t",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}
}

// TestRound4 covers fragments read as a subpath, relative paths read as hosts,
// credentials in names and namespaces, quoted keys, other names of the local machine,
// and encoded query or fragment characters in paths.
func TestRound4(t *testing.T) {
	for _, value := range []string{
		"pkg:generic/foo?download_url=https://mega.nz/file/AbCdEf#s3cr3t",
		"pkg:generic/foo?vcs_url=https://h.com/r#s3cr3t/abc",
		"pkg:generic/foo?repository_url=vendor/s3cr3t-index",
		"pkg:generic/foo?vcs_url=https://h.com/r&s3cr3t0123456789=x",
		"pkg:generic/s3cr3t%40github.com/org/repo",
		"pkg:generic/s3cr3t%2540github.com/org/repo",
		"pkg:generic/foo?repository_url=https://host.com/r%253Fs3cr3t%253Dabc",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, strings.ToLower(err.Error()), "s3cr3t")
		})
	}

	for _, registry := range []string{
		"vendor/crates-index",
		"home/alice/.m2/repository",
		"https://localhost.localdomain/x",
		"https://ip6-localhost/x",
		"https://[::127.0.0.1]/x",
		"https://[::1]/x",
		"https://host.docker.internal/x",
		"https://host.com/r%253Ftoken",
	} {
		t.Run(registry, func(t *testing.T) {
			got, err := RepositoryURL(registry)
			require.ErrorIs(t, err, ErrInvalidRepositoryURL)
			assert.Empty(t, got)
		})
	}

	for _, repoURL := range []string{
		"https://github.com/o/r%3Ftoken%3Dx",
		"https://github.com/o/r%23token",
		"https://github.com/o/r;token",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
		})
	}

	_, err := Build("golang", "https://user:ghp_tok@git.example.com/org", "mod", nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "ghp_tok")
	_, err = Build("npm", "", "https://user:tok@registry.example.com/pkg", nil)
	require.Error(t, err)

	// Registries without scheme keep working: a qualified host, an address or a port.
	for registry, want := range map[string]string{
		"ghcr.io/org/charts": "https://ghcr.io/org/charts",
		"registry:5000":      "https://registry:5000",
		"10.0.0.5/repo":      "https://10.0.0.5/repo",
	} {
		got, err := RepositoryURL(registry)
		require.NoError(t, err, registry)
		assert.Equal(t, want, got)
	}

	// An npm scope keeps its "@".
	got, err := Build("npm", "@updatecli", "website", nil)
	require.NoError(t, err)
	assert.Equal(t, "pkg:npm/%40updatecli/website", got)
}

// TestRound5 covers urls given "https://" in front of another scheme, local paths and
// credential pairs in plain qualifiers, more names of the local machine, and errors
// for purls without "/".
func TestRound5(t *testing.T) {
	for _, registry := range []string{
		"https://file:///home/alice/index",
		"https://unix:///home/alice/index",
		"https://file//home/alice/index",
		"https://localhost4/x",
		"https://localhost4.localdomain4/x",
	} {
		t.Run(registry, func(t *testing.T) {
			got, err := RepositoryURL(registry)
			require.ErrorIs(t, err, ErrInvalidRepositoryURL)
			assert.Empty(t, got)
		})
	}

	for _, repoURL := range []string{
		"https://file:///home/alice/gitea/o/r",
		"https://localhost4.localdomain4/home/alice/repo",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
		})
	}

	got, err := FromRepo("https://file:///home/alice/gitea", "", "o", "r")
	require.Error(t, err)
	assert.Empty(t, got)

	for _, value := range []string{
		"pkg:generic/x?file_name=%2Fhome%2Fs3cr3t%2F.ssh%2Fid_rsa",
		"pkg:generic/x?file_name=C:/Users/s3cr3t/x",
		"pkg:generic/x?file_name=s3cr3t/x",
		"pkg:generic/x?file_name=..%2F..%2Fs3cr3t",
		"pkg:generic/x?checksum=user:s3cr3t",
		"pkg:generic/x?tag=~s3cr3t",
		"pkg:abcs3cr3ttoken123",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}

	// Plain qualifiers keep working.
	got, err = Canonical("pkg:docker/app?platform=linux/amd64&checksum=sha256:3f2a&file_name=app.tar")
	require.NoError(t, err)
	assert.Equal(t, "pkg:docker/app?checksum=sha256:3f2a&file_name=app.tar&platform=linux%2Famd64", got)
}

// TestRound6 covers forge urls with a forbidden scheme, qualifiers split from an
// unencoded url, and local paths in names, namespaces and plain qualifiers.
func TestRound6(t *testing.T) {
	for _, baseURL := range []string{
		"file://fileserver.corp.example.com/home/alice",
		"smb://fileserver.corp.example.com/home/alice",
		"unix://fileserver.corp.example.com/home/alice",
		"ftp://fileserver.corp.example.com/home/alice",
	} {
		t.Run(baseURL, func(t *testing.T) {
			got, err := FromRepo(baseURL, "", "owner", "repo")
			require.Error(t, err)
			assert.Empty(t, got)
		})
	}

	for _, value := range []string{
		"pkg:generic/name?vcs_url=https://host.example.com/x&tag=s3cr3t",
		"pkg:generic/name?repository_url=https://host.example.com/x&user=s3cr3t",
		"pkg:generic/C:%5CUsers%5Cs3cr3t/name",
		"pkg:generic/..%2F..%2Fs3cr3t/name",
		"pkg:generic/~s3cr3t/name",
		"pkg:generic/name?arch=home/s3cr3t/.ssh/id_rsa",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}

	got, err := FromRepo("", "github.com", "C:\\Users\\alice", "r")
	require.Error(t, err)
	assert.Empty(t, got)

	// A url qualifier written unencoded may come last, or be encoded.
	got, err = Canonical("pkg:generic/name?tag=v1&vcs_url=https://host.example.com/x")
	require.NoError(t, err)
	assert.Equal(t, "pkg:generic/name?tag=v1&vcs_url=git%2Bhttps:%2F%2Fhost.example.com%2Fx", got)
	got, err = Canonical("pkg:generic/name?vcs_url=https:%2F%2Fhost.example.com%2Fx&tag=v1")
	require.NoError(t, err)
	assert.Equal(t, "pkg:generic/name?tag=v1&vcs_url=git%2Bhttps:%2F%2Fhost.example.com%2Fx", got)
}

// TestRound7 checks that the machine running Updatecli is refused under its own
// hostname, its mDNS name and its interface addresses.
func TestRound7(t *testing.T) {
	hosts := []string{"alice-macbook.local", "my-laptop.local:4873"}
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		short, _, _ := strings.Cut(hostname, ".")
		hosts = append(hosts, hostname, short, short+":8080")
	}
	if addresses, err := net.InterfaceAddrs(); err == nil {
		for _, address := range addresses {
			if ipNet, ok := address.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
				hosts = append(hosts, net.JoinHostPort(ipNet.IP.String(), "8080"))
			}
		}
	}

	for _, host := range hosts {
		t.Run(host, func(t *testing.T) {
			got, err := RepositoryURL("https://" + host + "/home/alice/repo")
			require.ErrorIs(t, err, ErrInvalidRepositoryURL)
			assert.Empty(t, got)

			got, err = FromRepoURL("ssh://" + host + "/home/alice/src/repo")
			require.Error(t, err)
			assert.Empty(t, got)
		})
	}
}

// TestRound8 covers subpaths pointing to a home or parent directory, the
// "*.localdomain" names of the local machine, and encoded control characters.
func TestRound8(t *testing.T) {
	for _, value := range []string{
		"pkg:generic/x#~/.ssh/id_rsa",
		"pkg:generic/x#../home/alice",
		"pkg:generic/x#./home",
		"pkg:generic/x?vcs_url=https:%2F%2Fhost.example%2Fa%250Ab",
	} {
		t.Run(value, func(t *testing.T) {
			got, err := Canonical(value)
			require.Error(t, err)
			assert.Empty(t, got)
		})
	}

	got, err := Canonical("pkg:golang/github.com/updatecli/updatecli#pkg/core")
	require.NoError(t, err)
	assert.Equal(t, "pkg:golang/github.com/updatecli/updatecli#pkg/core", got)

	for _, repoURL := range []string{
		"mybox.localdomain:/home/alice/work/secret-repo",
		"ssh://mybox.localdomain/home/alice/work/secret-repo",
		"https://host.example/a%0Ab/repo",
		"https://host.example/a%00b/repo",
		"https://host.example/a%20b/repo",
	} {
		t.Run(repoURL, func(t *testing.T) {
			got, err := FromRepoURL(repoURL)
			require.Error(t, err)
			assert.Empty(t, got)
		})
	}

	_, err = Build("generic", "", "x", map[string]string{QualifierRepositoryURL: "https://host.example/a%0Ab"})
	require.Error(t, err)
	_, err = RepositoryURL("https://host.example/a%7Fb")
	require.ErrorIs(t, err, ErrInvalidRepositoryURL)
}

// TestEquivalentSpellings checks that equivalent spellings of a package, declared or
// inferred, give one identity, and that distinct packages keep distinct ones.
func TestEquivalentSpellings(t *testing.T) {
	canonical := func(raw string) string {
		t.Helper()
		got, err := Canonical(raw)
		require.NoError(t, err)
		return got
	}

	// PEP 503: runs of "-", "_" and "." fold into "-", case ignored.
	for _, name := range []string{"Foo.Bar", "foo__bar", "foo-_.bar", "FOO_BAR"} {
		got, err := Build("pypi", "", name, nil)
		require.NoError(t, err)
		assert.Equal(t, "pkg:pypi/foo-bar", got, name)
		assert.Equal(t, "pkg:pypi/foo-bar", canonical("pkg:pypi/"+name), name)
	}

	// The public Terraform registry, spelled out, is the default one.
	assert.Equal(t, "pkg:terraform/hashicorp/aws?type=provider",
		canonical("pkg:terraform/hashicorp/aws?repository_url=registry.terraform.io&type=provider"))
	assert.Equal(t, "pkg:terraform/acme/aws?repository_url=tf.example.com&type=provider",
		canonical("pkg:terraform/acme/aws?repository_url=tf.example.com&type=provider"))

	// A declared git vcs_url matches the identity inferred from any remote.
	inferred, err := FromRepoURL("git@git.example.com:org/repo.git")
	require.NoError(t, err)
	for _, vcsURL := range []string{
		"git+ssh://git@git.example.com/org/repo.git",
		"git+ssh:%2F%2Fgit@git.example.com:2222%2Forg%2Frepo.git",
		"https://git.example.com/org/repo/",
		"git+https://git.example.com:443/org/repo.git",
	} {
		assert.Equal(t, inferred, canonical("pkg:generic/repo?vcs_url="+vcsURL), vcsURL)
	}
	_, err = Canonical("pkg:generic/repo?vcs_url=https:%2F%2Fgit.example.com%2Forg%2Frepo%3Ftoken%3Dx")
	require.Error(t, err)

	// A non-default web port tells forge instances apart, a default one does not.
	onPort, err := FromRepoURL("https://git.example.com:8443/org/repo.git")
	require.NoError(t, err)
	assert.Equal(t, "pkg:generic/repo?vcs_url=git%2Bhttps:%2F%2Fgit.example.com:8443%2Forg%2Frepo", onPort)
	fromInstance, err := FromRepo("https://git.example.com:8443", "", "org", "repo")
	require.NoError(t, err)
	assert.Equal(t, onPort, fromInstance)
	fromDefaultPort, err := FromRepo("https://git.example.com:443/", "", "org", "repo")
	require.NoError(t, err)
	assert.Equal(t, inferred, fromDefaultPort)
	github, err := FromRepoURL("ssh://git@github.com:22/updatecli/updatecli.git")
	require.NoError(t, err)
	assert.Equal(t, "pkg:github/updatecli/updatecli", github)

	// A http remote on port 443 keeps that port, and its canonical form is stable.
	httpOn443, err := FromRepoURL("http://git.example.com:443/org/repo.git")
	require.NoError(t, err)
	assert.Equal(t, "pkg:generic/repo?vcs_url=git%2Bhttp:%2F%2Fgit.example.com:443%2Forg%2Frepo", httpOn443)
	assert.Equal(t, httpOn443, canonical(httpOn443))
	assert.Equal(t, httpOn443, canonical("pkg:generic/repo?vcs_url=http:%2F%2Fgit.example.com:443%2Forg%2Frepo"))
	fromHTTPInstance, err := FromRepo("http://git.example.com:443", "", "org", "repo")
	require.NoError(t, err)
	assert.Equal(t, httpOn443, fromHTTPInstance)
	for _, p := range []string{onPort, inferred, gitea(t)} {
		assert.Equal(t, p, canonical(p), "canonical form must be stable")
	}
	fromHTTP, err := FromRepo("http://git.example.com", "", "org", "repo")
	require.NoError(t, err)
	assert.Equal(t, inferred, fromHTTP)

	// An instance sub-path keeps working, an encoded delimiter in it is refused.
	gitea, err := FromRepo("https://example.com/gitea/", "", "org", "repo")
	require.NoError(t, err)
	assert.Equal(t, "pkg:generic/repo?vcs_url=git%2Bhttps:%2F%2Fexample.com%2Fgitea%2Forg%2Frepo", gitea)
	for _, base := range []string{"https://example.com/x/y%23z", "https://example.com/a%3Fb", "https://example.com/a%2F..%2Fb%3B"} {
		got, err := FromRepo(base, "", "org", "repo")
		require.Error(t, err, base)
		assert.Empty(t, got)
	}
}

func gitea(t *testing.T) string {
	t.Helper()
	got, err := FromRepo("https://example.com/gitea", "", "org", "repo")
	require.NoError(t, err)
	return got
}

// TestCanonicalDefaultPort checks that a manifest purl naming a registry on the default
// port of its scheme agrees with one naming it without port.
func TestCanonicalDefaultPort(t *testing.T) {
	tests := []struct {
		purl string
		want string
	}{
		{purl: "pkg:helm/mychart?repository_url=https://charts.example.com:443/stable", want: "pkg:helm/mychart?repository_url=https:%2F%2Fcharts.example.com%2Fstable"},
		{purl: "pkg:helm/mychart?repository_url=http://charts.example.com:443/stable", want: "pkg:helm/mychart?repository_url=http:%2F%2Fcharts.example.com:443%2Fstable"},
		{purl: "pkg:npm/left-pad?repository_url=https://registry.npmjs.org:443", want: "pkg:npm/left-pad"},
	}

	for _, tt := range tests {
		got, err := Canonical(tt.purl)
		require.NoError(t, err)
		assert.Equal(t, tt.want, got)
	}
}

func TestRoutesBeyondPath(t *testing.T) {
	for raw, want := range map[string]bool{
		"":                                        false,
		"https://charts.example.com/stable":       false,
		"https://charts.example.com/stable/":      false,
		"https://charts.example.com/?feed=a":      true,
		"https://charts.example.com/?":            true,
		"https://charts.example.com/#main":        true,
		"https://charts.example.com/a%2Fb":        true,
		"https://charts.example.com/a%2fb":        true,
		"https://charts.example.com/a%20b/stable": false,
	} {
		assert.Equal(t, want, RoutesBeyondPath(raw), raw)
	}
}

// TestBuildChecksMixedCaseURLQualifiers checks that a url qualifier key in any case is
// checked like the lower-cased one it is normalised to.
func TestBuildChecksMixedCaseURLQualifiers(t *testing.T) {
	_, err := Build("npm", "", "lib", map[string]string{"Repository_URL": "https://user:s3cr3t@npm.example.com/?token=x"})
	require.Error(t, err)
}

// TestCanonicalRefusesAbsoluteSubpath checks that an absolute subpath, whose leading
// "/" the parser strips, is refused, while a relative one is kept.
func TestCanonicalRefusesAbsoluteSubpath(t *testing.T) {
	for _, raw := range []string{"pkg:npm/lib#/home/alice/project", "pkg:npm/lib#%2Fhome%2Falice", "pkg:npm/lib#~/project"} {
		_, err := Canonical(raw)
		assert.Error(t, err, raw)
	}

	got, err := Canonical("pkg:npm/lib#dist/lib")
	require.NoError(t, err)
	assert.Equal(t, "pkg:npm/lib#dist/lib", got)
}

// TestRepositoryURLKeepsEscapedSeparator checks that an escaped "/" in a registry path
// stays escaped, so it doesn't give the identity of a real "/", while literal trailing
// slashes are trimmed.
func TestRepositoryURLKeepsEscapedSeparator(t *testing.T) {
	escaped, err := RepositoryURL("https://charts.example.com/team%2Fstable/")
	require.NoError(t, err)
	assert.Equal(t, "https://charts.example.com/team%2Fstable", escaped)

	plain, err := RepositoryURL("https://charts.example.com/team/stable/")
	require.NoError(t, err)
	assert.Equal(t, "https://charts.example.com/team/stable", plain)

	got, err := Canonical("pkg:helm/app?repository_url=https://charts.example.com/team%252Fstable")
	require.NoError(t, err)
	assert.NotEqual(t, "pkg:helm/app?repository_url=https:%2F%2Fcharts.example.com%2Fteam%2Fstable", got)
}
