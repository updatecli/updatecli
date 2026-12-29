package changelog

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-github/v69/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

func TestSearch(t *testing.T) {
	testdata := []struct {
		name           string
		changelog      Changelog
		from           string
		to             string
		expectedResult result.Changelogs
	}{
		{
			// Without a range, every release would flood the changelog.
			name: "no range returns no changelog",
			changelog: Changelog{
				Owner:      "updatecli-test",
				Repository: "updatecli",
				VersionFilter: version.Filter{
					Kind: "semver",
				},
			},
		},
		{
			name: "get one changelog",
			changelog: Changelog{
				Owner:      "updatecli-test",
				Repository: "updatecli",
				VersionFilter: version.Filter{
					Kind: "semver",
				},
			},
			from: "v0.99.3",
			to:   "v0.99.3",
			expectedResult: result.Changelogs{
				{Title: "v0.99.3"},
			},
		},
		{
			name: "reverse changelog",
			changelog: Changelog{
				Owner:      "updatecli-test",
				Repository: "updatecli",
				VersionFilter: version.Filter{
					Kind: "semver",
				},
			},
			from: "v0.99.3",
			to:   "v0.99.2",
			expectedResult: result.Changelogs{
				{Title: "v0.99.3"},
			},
		},
		{
			name: "filter changelog",
			changelog: Changelog{
				Owner:      "updatecli-test",
				Repository: "updatecli",
				VersionFilter: version.Filter{
					Kind: "semver",
				},
			},
			from: "v0.99.2",
			to:   "v0.99.3",
			expectedResult: result.Changelogs{
				{Title: "v0.99.3"},
			},
		},
		{
			name: "get filter changelog from cache",
			changelog: Changelog{
				Owner:      "updatecli-test",
				Repository: "updatecli",
				VersionFilter: version.Filter{
					Kind: "semver",
				},
			},
			from: "v0.99.2",
			to:   "v0.99.3",
			expectedResult: result.Changelogs{
				{Title: "v0.99.3"},
			},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {

			if os.Getenv("GITHUB_TOKEN") != "" {
				tt.changelog.Token = os.Getenv("GITHUB_TOKEN")
			}

			gotResults, err := tt.changelog.Search(tt.from, tt.to)
			require.NoError(t, err)

			require.Equal(t, len(tt.expectedResult), len(gotResults))

			for i := range tt.expectedResult {
				assert.Equal(t, tt.expectedResult[i].Title, gotResults[i].Title)
			}
		})
	}
}

func TestSearchReleaseRange(t *testing.T) {
	var releases []*github.RepositoryRelease
	for _, tag := range []string{"v6.2.4", "v6.2.3", "v6.2.2", "v6.2.1", "v6.2.0", "v6.1.0", "v6.0.1"} {
		releases = append(releases, &github.RepositoryRelease{
			TagName: github.Ptr(tag),
			HTMLURL: github.Ptr("https://github.com/owner/repo/releases/tag/" + tag),
		})
	}

	testdata := []struct {
		name     string
		from     string
		to       string
		expected []string
	}{
		{
			name:     "from without v prefix",
			from:     "6.1.0",
			to:       "v6.2.4",
			expected: []string{"v6.2.4", "v6.2.3", "v6.2.2", "v6.2.1", "v6.2.0"},
		},
		{
			name:     "same version",
			from:     "v6.2.0",
			to:       "v6.2.0",
			expected: []string{"v6.2.0"},
		},
		{
			name:     "downgrade",
			from:     "v6.2.4",
			to:       "v6.2.0",
			expected: []string{"v6.2.4"},
		},
		{
			name:     "to without v prefix",
			from:     "v6.1.0",
			to:       "6.2.4",
			expected: []string{"v6.2.4", "v6.2.3", "v6.2.2", "v6.2.1", "v6.2.0"},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			c := Changelog{
				Owner:         "owner",
				Repository:    "repo",
				Token:         "unused",
				VersionFilter: version.Filter{Kind: "semver"},
			}

			Catalog = map[string][]*github.RepositoryRelease{
				generateCatalogID(c.URL, c.Owner, c.Repository, tt.from, tt.to): releases,
			}
			t.Cleanup(func() { Catalog = nil })

			// The second search is served from the cache filled by the first.
			for range 2 {
				got, err := c.Search(tt.from, tt.to)
				require.NoError(t, err)

				var gotTitles []string
				for _, r := range got {
					gotTitles = append(gotTitles, r.Title)
				}
				assert.Equal(t, tt.expected, gotTitles)
			}
		})
	}
}

// TestSearchSelection covers the range selection shared with the other forges,
// on releases listed in publication order, as the GitHub API returns them.
func TestSearchSelection(t *testing.T) {
	// A maintained 1.x branch: 1.9.5 was published after 2.0.0.
	published := []string{"v2.1.0", "v1.9.5", "v2.0.0", "v1.9.0", "app-v3.0.0", "app-v2.0.0"}
	var releases []*github.RepositoryRelease
	for _, tag := range published {
		releases = append(releases, &github.RepositoryRelease{TagName: github.Ptr(tag)})
	}

	testdata := []struct {
		name     string
		filter   version.Filter
		from     string
		to       string
		expected []string
	}{
		{
			name:     "semver by default orders by version, not publication",
			from:     "v1.9.5",
			to:       "v2.1.0",
			expected: []string{"v2.1.0", "v2.0.0"},
		},
		{
			name:     "latest is the default kind and orders by version too",
			filter:   version.Filter{Kind: "latest"},
			from:     "v1.9.5",
			to:       "v2.1.0",
			expected: []string{"v2.1.0", "v2.0.0"},
		},
		{
			name:     "regex keeps the publication order",
			filter:   version.Filter{Kind: "regex", Pattern: "^v"},
			from:     "v2.0.0",
			to:       "v2.1.0",
			expected: []string{"v2.1.0", "v1.9.5"},
		},
		{
			name:     "regex/semver orders the versions the regex extracts",
			filter:   version.Filter{Kind: "regex/semver", Regex: `^app-v(\d+\.\d+\.\d+)$`},
			from:     "app-v2.0.0",
			to:       "app-v3.0.0",
			expected: []string{"app-v3.0.0"},
		},
		{
			name:     "without a current version, only the new release",
			to:       "v2.1.0",
			expected: []string{"v2.1.0"},
		},
		{
			name:     "unknown kinds return only the new release",
			filter:   version.Filter{Kind: "unknown"},
			from:     "v1.9.0",
			to:       "v2.1.0",
			expected: []string{"v2.1.0"},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			c := Changelog{Owner: "owner", Repository: "repo", Token: "unused", VersionFilter: tt.filter}

			Catalog = map[string][]*github.RepositoryRelease{
				generateCatalogID(c.URL, c.Owner, c.Repository, tt.from, tt.to): releases,
			}
			t.Cleanup(func() { Catalog = nil })

			got, err := c.Search(tt.from, tt.to)
			require.NoError(t, err)

			var gotTitles []string
			for _, r := range got {
				gotTitles = append(gotTitles, r.Title)
			}
			assert.Equal(t, tt.expected, gotTitles)
			// The cached list keeps the API order for the next lookup.
			assert.Equal(t, "v2.1.0", releases[0].GetTagName())
			assert.Equal(t, "v1.9.5", releases[1].GetTagName())
		})
	}
}

// TestSearchSelectionByKind covers the version kinds compared by their own
// rules, on releases whose publication order differs from their version order.
func TestSearchSelectionByKind(t *testing.T) {
	testdata := []struct {
		name      string
		filter    version.Filter
		published []string
		from      string
		to        string
		expected  []string
	}{
		{
			name:      "time compares dates with the filter layout",
			filter:    version.Filter{Kind: "time", Pattern: "2006.01.02"},
			published: []string{"2026.03.01", "2026.01.15", "2026.02.01", "2026.01.01"},
			from:      "2026.01.01",
			to:        "2026.03.01",
			expected:  []string{"2026.03.01", "2026.02.01", "2026.01.15"},
		},
		{
			name:      "time defaults to the filter's default layout",
			filter:    version.Filter{Kind: "time"},
			published: []string{"2026-03-01", "2026-01-15", "nightly", "2026-02-01", "2026-01-01"},
			from:      "2026-01-01",
			to:        "2026-03-01",
			expected:  []string{"2026-03-01", "2026-02-01", "2026-01-15"},
		},
		{
			name:      "regex/time compares the dates the regex extracts",
			filter:    version.Filter{Kind: "regex/time", Regex: `^build-(\d{8})$`, Pattern: "20060102"},
			published: []string{"build-20260301", "build-20260115", "build-20260201", "build-20260101"},
			from:      "build-20260101",
			to:        "build-20260301",
			expected:  []string{"build-20260301", "build-20260201", "build-20260115"},
		},
		{
			name:      "pep440 compares PEP 440 versions",
			filter:    version.Filter{Kind: "pep440"},
			published: []string{"1.3.0", "1.2.0rc1", "1.1.0.post1", "1.2.0", "1.0.0"},
			from:      "1.0.0",
			to:        "1.3.0",
			expected:  []string{"1.3.0", "1.2.0", "1.2.0rc1", "1.1.0.post1"},
		},
		{
			name:      "lex compares tags as strings",
			filter:    version.Filter{Kind: "lex"},
			published: []string{"release-c", "release-a", "release-b"},
			from:      "release-a",
			to:        "release-c",
			expected:  []string{"release-c", "release-b"},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			var releases []*github.RepositoryRelease
			for _, tag := range tt.published {
				releases = append(releases, &github.RepositoryRelease{TagName: github.Ptr(tag)})
			}

			c := Changelog{Owner: "owner", Repository: "repo", Token: "unused", VersionFilter: tt.filter}
			Catalog = map[string][]*github.RepositoryRelease{
				generateCatalogID(c.URL, c.Owner, c.Repository, tt.from, tt.to): releases,
			}
			t.Cleanup(func() { Catalog = nil })

			got, err := c.Search(tt.from, tt.to)
			require.NoError(t, err)

			var gotTitles []string
			for _, r := range got {
				gotTitles = append(gotTitles, r.Title)
			}
			assert.Equal(t, tt.expected, gotTitles)
		})
	}
}

// TestSearchUsesUpdatecliHTTPClient checks that release lookups go through the
// Updatecli HTTP client, which retries a rate limited request and identifies
// Updatecli traffic.
func TestSearchUsesUpdatecliHTTPClient(t *testing.T) {
	Catalog = nil
	t.Cleanup(func() { Catalog = nil })

	var calls atomic.Int32
	var userAgent atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/repos/owner/repo/releases" {
			http.NotFound(w, r)
			return
		}
		userAgent.Store(r.Header.Get("User-Agent"))
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"tag_name":"v2.0.0","body":"Next"},{"tag_name":"v1.0.0"}]`)
	}))
	defer server.Close()

	c := Changelog{URL: server.URL, Owner: "owner", Repository: "repo", Token: "unused"}
	got, err := c.Search("v1.0.0", "v2.0.0")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "v2.0.0", got[0].Title)
	assert.Equal(t, "Next", got[0].Body)
	assert.Equal(t, int32(2), calls.Load(), "the rate limited request should be retried")
	assert.True(t, strings.HasPrefix(userAgent.Load().(string), "Updatecli"), userAgent.Load())
}
