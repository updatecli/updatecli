package changelog

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/google/go-github/v69/github"
	"github.com/shurcooL/githubv4"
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
			name: "get all changelogs",
			changelog: Changelog{
				Owner:      "updatecli-test",
				Repository: "updatecli",
				VersionFilter: version.Filter{
					Kind: "semver",
				},
			},
			expectedResult: result.Changelogs{
				{Title: "v0.99.3"},
				{Title: "v0.99.2"},
				{Title: "v0.99.1"},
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

func TestAuthenticatedReleases(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Variables struct{ Repository, After string }
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		if request.Variables.After == "" {
			fmt.Fprint(w, `{"data":{"repository":{"visibility":"PUBLIC","releases":{
				"nodes":[{"tagName":"v3.0.0","isDraft":true,"description":"Draft notes"},
				         {"tagName":"v2.0.0","description":"Second release"}],
				"pageInfo":{"hasNextPage":true,"endCursor":"next"}
			}}}}`)
			return
		}
		assert.Equal(t, "next", request.Variables.After)
		fmt.Fprintf(w, `{"data":{"repository":{"visibility":%q,"releases":{
			"nodes":[{"tagName":"v1.0.0","description":"First release"}]
		}}}}`, request.Variables.Repository)
	}))
	defer server.Close()

	client := githubv4.NewEnterpriseClient(server.URL, server.Client())
	for _, repo := range []string{"PRIVATE", "INTERNAL", "UNKNOWN"} {
		releases, err := getReleasesFromGraphQL(client, "owner", repo)
		require.NoError(t, err)
		assert.Empty(t, releases)
	}

	releases, err := getReleasesFromGraphQL(client, "owner", "PUBLIC")
	require.NoError(t, err)
	require.Len(t, releases, 2)
	assert.Equal(t, "Second release", releases[0].GetBody())
	assert.Equal(t, "First release", releases[1].GetBody())
}

func TestSearchEnterpriseReleases(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v3/repos/owner/repo/releases", r.URL.Path)
		assert.Empty(t, r.Header.Get("Authorization"))
		fmt.Fprint(w, `[{"tag_name":"v1.0.0","body":"Public notes","html_url":"https://example.com/v1.0.0"}]`)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	u.User = url.UserPassword("user", "password")
	c := Changelog{URL: u.String(), Owner: "owner", Repository: "repo", Token: "test-token"}
	got, err := c.Search("", "v1.0.0")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "Public notes", got[0].Body)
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

func TestSortBySemver(t *testing.T) {
	testdata := []struct {
		name                   string
		releases               []*github.RepositoryRelease
		expectedSortedReleases []*github.RepositoryRelease
	}{
		{
			releases: []*github.RepositoryRelease{
				{TagName: github.Ptr("v0.4.0")},
				{TagName: github.Ptr("v0.5.0")},
				{TagName: github.Ptr("v0.3.0")},
			},
			expectedSortedReleases: []*github.RepositoryRelease{
				{TagName: github.Ptr("v0.5.0")},
				{TagName: github.Ptr("v0.4.0")},
				{TagName: github.Ptr("v0.3.0")},
			},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			sortReleasesBySemver(&tt.releases)

			require.Equal(t, len(tt.expectedSortedReleases), len(tt.releases))

			for i := range tt.expectedSortedReleases {
				assert.Equal(t, *tt.expectedSortedReleases[i].TagName, *tt.releases[i].TagName)
			}
		})
	}
}
