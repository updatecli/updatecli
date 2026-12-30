package tag

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
)

func TestChangelog(t *testing.T) {
	tests := []struct {
		name         string
		url          string
		credentials  bool
		from         string
		to           string
		wantRequests int
		want         func(base string) *result.Changelogs
	}{
		{
			name:         "tags with a slash use the comparison page",
			url:          "/stash",
			from:         "v1.0.0",
			to:           "release/v1.1.0",
			wantRequests: 1,
			want: func(base string) *result.Changelogs {
				return wantCompareChangelog(base, "v1.0.0", "release/v1.1.0")
			},
		},
		{
			name: "a single tag uses its browse page",
			url:  "/stash/",
			to:   "v1.1.0",
			want: func(base string) *result.Changelogs {
				return wantTagChangelog(base, "v1.1.0")
			},
		},
		{
			name: "identical versions use the tag page",
			url:  "/stash",
			from: "v1.1.0",
			to:   "v1.1.0",
			want: func(base string) *result.Changelogs {
				return wantTagChangelog(base, "v1.1.0")
			},
		},
		{
			name:         "credentials query and fragment are removed",
			url:          "/stash/?view=1#top",
			credentials:  true,
			from:         "v1.0.0",
			to:           "release/v1.1.0",
			wantRequests: 1,
			want: func(base string) *result.Changelogs {
				return wantCompareChangelog(base, "v1.0.0", "release/v1.1.0")
			},
		},
		{
			name: "an empty target has no changelog",
			url:  "/stash",
			from: "v1.0.0",
		},
		{
			name: "an invalid server URL has no changelog",
			url:  "://example.test",
			to:   "v1.1.0",
		},
		{
			name:         "an unknown previous tag keeps the browse link",
			url:          "/stash",
			from:         "unknown",
			to:           "v1.1.0",
			wantRequests: 1,
			want: func(base string) *result.Changelogs {
				return wantTagChangelog(base, "v1.1.0")
			},
		},
		{
			name:         "a transformed previous tag resolves to the repository tag",
			url:          "/stash",
			from:         "1.0.0",
			to:           "v1.1.0",
			wantRequests: 1,
			want: func(base string) *result.Changelogs {
				return wantCompareChangelog(base, "v1.0.0", "v1.1.0")
			},
		},
		{
			name:         "a transformed previous tag equal to the target keeps the browse link",
			url:          "/stash",
			from:         "1.0.0",
			to:           "v1.0.0",
			wantRequests: 1,
			want: func(base string) *result.Changelogs {
				return wantTagChangelog(base, "v1.0.0")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/rest/api/1.0/projects/updatecli/repos/updatecli/tags") {
					fmt.Fprint(w, `{"values":[{"displayId":"v1.0.0","latestCommit":"abc123"}],"isLastPage":true}`)

					return
				}
				w.WriteHeader(http.StatusNotFound)
			}))
			defer server.Close()

			rawURL := tt.url
			if !strings.HasPrefix(rawURL, "://") {
				rawURL = server.URL + rawURL
			}
			if tt.credentials {
				u, err := url.Parse(rawURL)
				require.NoError(t, err)
				u.User = url.UserPassword("user", "secret")
				rawURL = u.String()
			}

			var g *Stash
			if strings.HasPrefix(rawURL, "://") {
				g = &Stash{spec: Spec{Owner: "updatecli", Repository: "updatecli"}}
				g.spec.URL = rawURL
			} else {
				var err error
				g, err = New(map[string]interface{}{
					"url":        rawURL,
					"owner":      "updatecli",
					"repository": "updatecli",
				})
				require.NoError(t, err)
			}

			if tt.want == nil {
				assert.Nil(t, g.Changelog(tt.from, tt.to))
			} else {
				assert.Equal(t, tt.want(server.URL), g.Changelog(tt.from, tt.to))
			}
			assert.Equal(t, tt.wantRequests, requests)
		})
	}
}

func wantCompareChangelog(base, from, to string) *result.Changelogs {
	link := base + "/stash/projects/updatecli/repos/updatecli/compare/commits?sourceBranch=" +
		url.QueryEscape("refs/tags/"+to) + "&targetBranch=" + url.QueryEscape("refs/tags/"+from)
	return &result.Changelogs{{
		Title: to,
		Body:  fmt.Sprintf("No release notes found for tag %q, see %s", to, link),
		URL:   link,
	}}
}

func wantTagChangelog(base, tag string) *result.Changelogs {
	link := base + "/stash/projects/updatecli/repos/updatecli/browse?at=" + url.QueryEscape("refs/tags/"+tag)
	return &result.Changelogs{{
		Title: tag,
		Body:  fmt.Sprintf("No release notes found for tag %q, see %s", tag, link),
		URL:   link,
	}}
}
