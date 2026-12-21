package forge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/updatecli/updatecli/pkg/core/result"
)

func TestParseRepository(t *testing.T) {
	tests := []struct {
		raw          string
		wantHost     string
		wantSegments []string
		wantParsed   bool
	}{
		{raw: "https://codeberg.org/forgejo/forgejo", wantHost: "codeberg.org", wantSegments: []string{"forgejo", "forgejo"}, wantParsed: true},
		{raw: "https://codeberg.org/forgejo/forgejo.git", wantHost: "codeberg.org", wantSegments: []string{"forgejo", "forgejo.git"}, wantParsed: true},
		{raw: "https://Gitea.com/gitea/tea/", wantHost: "gitea.com", wantSegments: []string{"gitea", "tea"}, wantParsed: true},
		{raw: "git+https://github.com/owner/repo.git", wantHost: "github.com", wantSegments: []string{"owner", "repo.git"}, wantParsed: true},
		{raw: "git+ssh://git@github.com/owner/repo.git", wantHost: "github.com", wantSegments: []string{"owner", "repo.git"}, wantParsed: true},
		{raw: "git@gitlab.com:group/sub/project.git", wantHost: "gitlab.com", wantSegments: []string{"group", "sub", "project.git"}, wantParsed: true},
		{raw: "github.com/owner/repo/v2", wantHost: "github.com", wantSegments: []string{"owner", "repo", "v2"}, wantParsed: true},
		{raw: "https://github.com/owner/repo/tree/main?tab=readme#top", wantHost: "github.com", wantSegments: []string{"owner", "repo", "tree", "main"}, wantParsed: true},
		{raw: "gitlab.com/group/project?ref=main", wantHost: "gitlab.com", wantSegments: []string{"group", "project"}, wantParsed: true},
		{raw: "https://codeberg.org/owner/.git", wantHost: "codeberg.org", wantSegments: []string{"owner", ".git"}, wantParsed: true},
		{raw: "https://github.com/owner/repo.git/tree/main", wantHost: "github.com", wantSegments: []string{"owner", "repo.git", "tree", "main"}, wantParsed: true},
		{raw: "git@codeberg.org"},
		{raw: ""},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			got, ok := ParseRepository(tt.raw)
			assert.Equal(t, tt.wantParsed, ok)
			assert.Equal(t, tt.wantHost, got.Host)
			assert.Equal(t, tt.wantSegments, got.Segments)
		})
	}
}

// fakeSearch replaces the providers' search functions for the test, recording
// which forge and project were asked for.
func fakeSearch(t *testing.T) *[]string {
	t.Helper()
	original := providers
	t.Cleanup(func() { providers = original })

	var calls []string
	providers = make([]provider, len(original))
	copy(providers, original)
	for i := range providers {
		name := providers[i].name
		providers[i].search = func(repo Repository, project, from, to string) (result.Changelogs, error) {
			calls = append(calls, name+" "+repo.BaseURL()+" "+project)
			return result.Changelogs{{Title: to}}, nil
		}
	}
	return &calls
}

func TestSearch(t *testing.T) {
	tests := []struct {
		raw      string
		wantCall string
	}{
		{raw: "https://github.com/updatecli/updatecli", wantCall: "GitHub https://github.com updatecli/updatecli"},
		{raw: "git+https://github.com/updatecli/updatecli.git", wantCall: "GitHub https://github.com updatecli/updatecli"},
		{raw: "https://github.com/updatecli/updatecli/tree/main/docs", wantCall: "GitHub https://github.com updatecli/updatecli"},
		{raw: "https://codeberg.org/forgejo/forgejo/src/branch/forgejo/README.md", wantCall: "Gitea https://codeberg.org forgejo/forgejo"},
		{raw: "git@gitea.com:gitea/tea.git", wantCall: "Gitea https://gitea.com gitea/tea"},
		{raw: "https://gitlab.com/gitlab-org/api/client-go", wantCall: "GitLab https://gitlab.com gitlab-org/api/client-go"},
		{raw: "https://gitlab.com/gitlab-org/gitlab/-/releases", wantCall: "GitLab https://gitlab.com gitlab-org/gitlab"},
		{raw: "git+ssh://git@gitlab.com/group/project.git", wantCall: "GitLab https://gitlab.com group/project"},
		{raw: "https://github.com/owner/repo.git/tree/main", wantCall: "GitHub https://github.com owner/repo"},
		{raw: "git+https://github.com/owner/repo.git/tree/main", wantCall: "GitHub https://github.com owner/repo"},
		{raw: "https://codeberg.org/owner/repo.git/src/branch/main", wantCall: "Gitea https://codeberg.org owner/repo"},
		// Gitea owner names may end in ".git": only the repository loses it.
		{raw: "https://gitea.com/sanketg.git/repo.git", wantCall: "Gitea https://gitea.com sanketg.git/repo"},
		{raw: "https://gitea.com/sanketg.git/repo/src/branch/main", wantCall: "Gitea https://gitea.com sanketg.git/repo"},
		{raw: "https://gitlab.com/group/sub/project.git/-/tree/main", wantCall: "GitLab https://gitlab.com group/sub/project"},
		{raw: "https://gitlab.com/group/sub/.git", wantCall: "GitLab https://gitlab.com group/sub"},
		// Not a repository, or not a known forge.
		{raw: "https://github.com/onlyowner"},
		{raw: "https://gitlab.com/group/-/issues"},
		{raw: "https://github.com/owner/.git"},
		// GitLab group paths can't end in ".git", so these name no project.
		{raw: "https://gitlab.com/group.git/sub/repo"},
		{raw: "https://gitlab.com/group/sub.git/repo/-/releases"},
		{raw: "https://gitea.example.com/owner/repo"},
		{raw: "https://bitbucket.org/owner/repo"},
		{raw: ""},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			calls := fakeSearch(t)
			got := Search(tt.raw, "1.0.0", "2.0.0")
			if tt.wantCall == "" {
				assert.Nil(t, got)
				assert.Empty(t, *calls)
				return
			}
			assert.Equal(t, &result.Changelogs{{Title: "2.0.0"}}, got)
			assert.Equal(t, []string{tt.wantCall}, *calls)
		})
	}
}

func TestSearchModulePath(t *testing.T) {
	tests := []struct {
		module      string
		wantHandled bool
		wantCall    string
	}{
		{module: "github.com/updatecli/updatecli", wantHandled: true, wantCall: "GitHub https://github.com updatecli/updatecli"},
		{module: "github.com/owner/repo/v2", wantHandled: true, wantCall: "GitHub https://github.com owner/repo"},
		{module: "github.com/owner/repo/sub/module", wantHandled: true, wantCall: "GitHub https://github.com owner/repo"},
		{module: "codeberg.org/owner/repo/v3", wantHandled: true, wantCall: "Gitea https://codeberg.org owner/repo"},
		// GitLab groups can be nested, so the project can't be told from the path.
		{module: "gitlab.com/group/sub/project"},
		// Vanity import paths need a go-get lookup.
		{module: "golang.org/x/net"},
		// A known forge but no repository: handled, without a request.
		{module: "github.com/onlyowner", wantHandled: true},
	}

	for _, tt := range tests {
		t.Run(tt.module, func(t *testing.T) {
			calls := fakeSearch(t)
			got, handled := SearchModulePath(tt.module, "v1.0.0", "v2.0.0")
			assert.Equal(t, tt.wantHandled, handled)
			if tt.wantCall == "" {
				assert.Nil(t, got)
				assert.Empty(t, *calls)
				return
			}
			assert.Equal(t, []string{tt.wantCall}, *calls)
		})
	}
}

func TestSearchReturnsNilWithoutReleases(t *testing.T) {
	original := providers
	t.Cleanup(func() { providers = original })
	providers = []provider{{
		name:    "Empty",
		matches: func(string) bool { return true },
		project: ownerRepository,
		search: func(Repository, string, string, string) (result.Changelogs, error) {
			return result.Changelogs{}, nil
		},
	}}

	assert.Nil(t, Search("https://example.com/owner/repo", "1.0.0", "2.0.0"))
}
