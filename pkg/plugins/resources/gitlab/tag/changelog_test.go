package tag

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
)

func TestChangelog(t *testing.T) {
	tests := []struct {
		name       string
		repository string
		status     int
		releases   string
		release    string
		tag        string
		from       string
		to         string
		want       func(base string) *result.Changelogs
	}{
		{
			name:       "releases between the tags",
			repository: "with-releases",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"v1.2.0","description":"Second","released_at":"2026-01-03T00:00:00Z","_links":{"self":"https://gitlab.example.com/r/-/releases/v1.2.0"}},
				{"tag_name":"v1.1.0","description":"First","released_at":"2026-01-02T00:00:00Z"},
				{"tag_name":"v1.0.0","description":"Old","released_at":"2026-01-01T00:00:00Z"}
			]`,
			from: "v1.0.0",
			to:   "v1.2.0",
			want: func(string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title:       "v1.2.0",
						Body:        "Second",
						PublishedAt: "2026-01-03 00:00:00 +0000 UTC",
						URL:         "https://gitlab.example.com/r/-/releases/v1.2.0",
					},
					{
						Title:       "v1.1.0",
						Body:        "First",
						PublishedAt: "2026-01-02 00:00:00 +0000 UTC",
					},
				}
			},
		},
		{
			name:       "annotated tag without a release",
			repository: "annotated",
			status:     http.StatusOK,
			releases:   `[]`,
			tag:        `{"name":"v1.1.0","message":"Release 1.1.0\n\nFixes the parser.\n","created_at":"2026-01-02T00:00:00Z"}`,
			from:       "v1.0.0",
			to:         "v1.1.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title:       "v1.1.0",
						Body:        "Release 1.1.0\n\nFixes the parser.",
						PublishedAt: "2026-01-02 00:00:00 +0000 UTC",
						URL:         base + "/updatecli/annotated/-/tags/v1.1.0",
					},
				}
			},
		},
		{
			name:       "lightweight tag without a release",
			repository: "lightweight",
			status:     http.StatusOK,
			releases:   `[]`,
			tag:        `{"name":"release/v1.1.0","message":"","commit":{"committed_date":"2026-01-02T00:00:00Z"}}`,
			from:       "release/v1.0.0",
			to:         "release/v1.1.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title:       "release/v1.1.0",
						Body:        "No release notes found for tag \"release/v1.1.0\", see " + base + "/updatecli/lightweight/-/tags/release/v1.1.0",
						PublishedAt: "2026-01-02 00:00:00 +0000 UTC",
						URL:         base + "/updatecli/lightweight/-/tags/release/v1.1.0",
					},
				}
			},
		},
		{
			// An older release in the range is not the release for the new tag,
			// so its notes would describe the wrong version: use the tag instead.
			name:       "intermediate release without a release for the new tag",
			repository: "intermediate",
			status:     http.StatusOK,
			releases:   `[{"tag_name":"v1.1.0","description":"First"}]`,
			tag:        `{"name":"v1.2.0","message":"Tagged 1.2.0"}`,
			from:       "v1.0.0",
			to:         "v1.2.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title: "v1.2.0",
						Body:  "Tagged 1.2.0",
						URL:   base + "/updatecli/intermediate/-/tags/v1.2.0",
					},
				}
			},
		},
		{
			name:       "downgrade to a tag with a release",
			repository: "downgrade",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"v2.0.0","description":"Newer"},
				{"tag_name":"v1.0.0","description":"Older"}
			]`,
			from: "v2.0.0",
			to:   "v1.0.0",
			want: func(string) *result.Changelogs {
				return &result.Changelogs{{Title: "v1.0.0", Body: "Older"}}
			},
		},
		{
			// "v1.0.0" and "1.0.0" are the same version, so the searches pick
			// whichever comes first. The release of the exact tag still wins.
			name:       "downgrade to a tag that only differs by prefix",
			repository: "prefixed",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"v2.0.0","description":"Newer"},
				{"tag_name":"v1.0.0","description":"Prefixed"},
				{"tag_name":"1.0.0","description":"Plain"}
			]`,
			release: `{"tag_name":"1.0.0","description":"Plain","released_at":"2026-01-01T00:00:00Z"}`,
			tag:     `{"name":"1.0.0","message":"Tagged 1.0.0"}`,
			from:    "v2.0.0",
			to:      "1.0.0",
			want: func(string) *result.Changelogs {
				return &result.Changelogs{{Title: "1.0.0", Body: "Plain", PublishedAt: "2026-01-01 00:00:00 +0000 UTC"}}
			},
		},
		{
			// Only "v1.0.0" has a release, which is still the notes for "1.0.0".
			name:       "release that only differs by prefix",
			repository: "alias",
			status:     http.StatusOK,
			releases:   `[{"tag_name":"v1.0.0","description":"Prefixed"}]`,
			tag:        `{"name":"1.0.0","message":"Tagged 1.0.0"}`,
			from:       "0.9.0",
			to:         "1.0.0",
			want: func(string) *result.Changelogs {
				return &result.Changelogs{{Title: "v1.0.0", Body: "Prefixed"}}
			},
		},
		{
			// Only the prefixed tags have releases, and the range is the same
			// as it would be for "v1.2.0".
			name:       "upgrade to a tag whose release only differs by prefix",
			repository: "alias-range",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"v1.2.0","description":"Third"},
				{"tag_name":"v1.1.0","description":"Second"},
				{"tag_name":"v0.9.0","description":"First"}
			]`,
			from: "0.9.0",
			to:   "1.2.0",
			want: func(string) *result.Changelogs {
				return &result.Changelogs{{Title: "v1.2.0", Body: "Third"}, {Title: "v1.1.0", Body: "Second"}}
			},
		},
		{
			// The release list leaves out upcoming releases, and so does the
			// lookup of the exact tag.
			name:       "upcoming release of the exact tag",
			repository: "upcoming",
			status:     http.StatusOK,
			releases:   `[]`,
			release:    `{"tag_name":"v1.1.0","description":"Not out yet","upcoming_release":true}`,
			tag:        `{"name":"v1.1.0","message":"Tagged 1.1.0"}`,
			from:       "v1.0.0",
			to:         "v1.1.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{{Title: "v1.1.0", Body: "Tagged 1.1.0", URL: base + "/updatecli/upcoming/-/tags/v1.1.0"}}
			},
		},
		{
			name:       "releases and tag endpoints fail",
			repository: "broken",
			status:     http.StatusNotFound,
			releases:   `{"message":"404 Project Not Found"}`,
			from:       "v1.0.0",
			to:         "v1.1.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title: "v1.1.0",
						Body:  "No release notes found for tag \"v1.1.0\", see " + base + "/updatecli/broken/-/tags/v1.1.0",
						URL:   base + "/updatecli/broken/-/tags/v1.1.0",
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/releases"):
					w.WriteHeader(tt.status)
					fmt.Fprint(w, tt.releases)
				case strings.Contains(r.URL.Path, "/releases/") && tt.release != "":
					fmt.Fprint(w, tt.release)
				case strings.Contains(r.URL.Path, "/repository/tags/") && tt.tag != "":
					fmt.Fprint(w, tt.tag)
				default:
					w.WriteHeader(http.StatusNotFound)
					fmt.Fprint(w, `{"message":"404 Not Found"}`)
				}
			}))
			defer server.Close()

			g, err := New(map[string]interface{}{
				"url":        server.URL,
				"owner":      "updatecli",
				"repository": tt.repository,
				"token":      "test-token",
			})
			require.NoError(t, err)

			assert.Equal(t, tt.want(server.URL), g.Changelog(tt.from, tt.to))
		})
	}
}

func TestTagURL(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{url: "", want: "https://gitlab.com/group/sub/project/-/tags/v1.0.0"},
		{url: "gitlab.example.com/api/v4", want: "https://gitlab.example.com/group/sub/project/-/tags/v1.0.0"},
		{url: "https://user:secret@example.test/gitlab/?view=1#top", want: "https://example.test/gitlab/group/sub/project/-/tags/v1.0.0"},
		{url: "https://example.test/gitlab/api/v4?view=1#top", want: "https://example.test/gitlab/group/sub/project/-/tags/v1.0.0"},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			g := Gitlab{spec: Spec{Owner: "group/sub", Repository: "project"}}
			g.spec.URL = tt.url

			got, ok := g.tagURL("v1.0.0")
			require.True(t, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
