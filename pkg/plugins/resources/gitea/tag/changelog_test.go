package tag

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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
		from       string
		to         string
		want       func(base string) *result.Changelogs
	}{
		{
			name:       "releases between the tags",
			repository: "with-releases",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"v1.2.0","body":"Second","published_at":"2026-01-03T00:00:00Z"},
				{"tag_name":"v1.1.0","body":"First","published_at":"2026-01-02T00:00:00Z"},
				{"tag_name":"v1.0.0","body":"Old","published_at":"2026-01-01T00:00:00Z"}
			]`,
			from: "v1.0.0",
			to:   "v1.2.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title:       "v1.2.0",
						Body:        "Second",
						PublishedAt: "2026-01-03 00:00:00 +0000 UTC",
						URL:         base + "/updatecli/with-releases/releases/tag/v1.2.0",
					},
					{
						Title:       "v1.1.0",
						Body:        "First",
						PublishedAt: "2026-01-02 00:00:00 +0000 UTC",
						URL:         base + "/updatecli/with-releases/releases/tag/v1.1.0",
					},
				}
			},
		},
		{
			name:       "tag without a release",
			repository: "tags-only",
			status:     http.StatusOK,
			releases:   `[]`,
			from:       "v1.0.0",
			to:         "release/v1.1.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title: "release/v1.1.0",
						Body:  "No release notes found for tag \"release/v1.1.0\", see " + base + "/updatecli/tags-only/src/tag/release/v1.1.0",
						URL:   base + "/updatecli/tags-only/src/tag/release/v1.1.0",
					},
				}
			},
		},
		{
			// Tags that aren't semver keep the server's order, and release-1
			// was created after release-2, so the server lists it first.
			name:       "releases out of version order",
			repository: "backport",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"release-1","body":"Backport","published_at":"2026-01-03T00:00:00Z"},
				{"tag_name":"release-2","body":"New","published_at":"2026-01-02T00:00:00Z"}
			]`,
			from: "release-1",
			to:   "release-2",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title: "release-2",
						Body:  "No release notes found for tag \"release-2\", see " + base + "/updatecli/backport/src/tag/release-2",
						URL:   base + "/updatecli/backport/src/tag/release-2",
					},
				}
			},
		},
		{
			// An older release in the range is not the release for the new tag,
			// so its notes would describe the wrong version: link the tag instead.
			name:       "intermediate release without a release for the new tag",
			repository: "intermediate",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"v1.1.0","body":"First","published_at":"2026-01-02T00:00:00Z"}
			]`,
			from: "v1.0.0",
			to:   "v1.2.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title: "v1.2.0",
						Body:  "No release notes found for tag \"v1.2.0\", see " + base + "/updatecli/intermediate/src/tag/v1.2.0",
						URL:   base + "/updatecli/intermediate/src/tag/v1.2.0",
					},
				}
			},
		},
		{
			// Only the exact tag counts, "ersion" is not the release for "version".
			name:       "non-version tag only matches exactly",
			repository: "names",
			status:     http.StatusOK,
			releases: `[
				{"tag_name":"ersion","body":"Other","published_at":"2026-01-02T00:00:00Z"},
				{"tag_name":"base","body":"Old","published_at":"2026-01-01T00:00:00Z"}
			]`,
			from: "base",
			to:   "version",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title: "version",
						Body:  "No release notes found for tag \"version\", see " + base + "/updatecli/names/src/tag/version",
						URL:   base + "/updatecli/names/src/tag/version",
					},
				}
			},
		},
		{
			name:       "releases endpoint fails",
			repository: "broken",
			status:     http.StatusNotFound,
			releases:   `{"message":"not found"}`,
			from:       "v1.0.0",
			to:         "v1.1.0",
			want: func(base string) *result.Changelogs {
				return &result.Changelogs{
					{
						Title: "v1.1.0",
						Body:  "No release notes found for tag \"v1.1.0\", see " + base + "/updatecli/broken/src/tag/v1.1.0",
						URL:   base + "/updatecli/broken/src/tag/v1.1.0",
					},
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/api/v1/repos/updatecli/"+tt.repository+"/releases", r.URL.Path)
				assert.Empty(t, r.Header.Get("Authorization"))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.releases)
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

func TestTagChangelogDropsQueryAndFragment(t *testing.T) {
	g, err := New(map[string]interface{}{
		"url":        "https://example.test/forge/?view=1#top",
		"owner":      "o",
		"repository": "r",
	})
	require.NoError(t, err)

	assert.Equal(t, &result.Changelogs{
		{
			Title: "v1.1.0",
			Body:  "No release notes found for tag \"v1.1.0\", see https://example.test/forge/o/r/src/tag/v1.1.0",
			URL:   "https://example.test/forge/o/r/src/tag/v1.1.0",
		},
	}, g.tagChangelog("v1.1.0"))
}
