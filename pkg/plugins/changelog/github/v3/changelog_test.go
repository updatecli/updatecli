package changelog

import (
	"os"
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
