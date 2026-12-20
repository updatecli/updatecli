package changelog

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/google/go-github/v69/github"
	"github.com/shurcooL/githubv4"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/vprefix"
	"github.com/updatecli/updatecli/pkg/plugins/scms/github/token"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

type Changelog struct {
	URL           string
	Owner         string
	Repository    string
	Token         string
	VersionFilter version.Filter
}

func (c *Changelog) getToken() string {
	if c.Token != "" {
		return c.Token
	}

	_, source, err := token.GetTokenSourceFromEnv()
	if err != nil {
		log.Debugln("failed to get GitHub token from environment variables")
	}
	if source == nil {
		_, source = token.GetFallbackTokenSourceFromEnv()
	}
	if source == nil {
		return ""
	}
	authToken, err := token.GetAccessToken(source)
	if err != nil {
		log.Debugln("failed to get GitHub access token, trying anonymously")
	}
	return authToken
}

func (c *Changelog) getReleases() ([]*github.RepositoryRelease, error) {
	baseURL, err := url.Parse(c.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid GitHub URL")
	}
	baseURL.User = nil
	baseURL.RawQuery = ""
	baseURL.ForceQuery = false
	baseURL.Fragment = ""

	rest := github.NewClient(nil)
	switch strings.ToLower(strings.TrimSuffix(baseURL.String(), "/")) {
	case "", "github.com", "https://github.com", "https://github.com:443", "https://api.github.com", "https://api.github.com:443":
		if authToken := c.getToken(); authToken != "" {
			client := githubv4.NewClient(rest.WithAuthToken(authToken).Client())
			releases, err := getReleasesFromGraphQL(client, c.Owner, c.Repository)
			if err == nil {
				return releases, nil
			}
			// A GraphQL error can contain the response body.
			log.Debugln("failed to query GitHub releases, trying anonymously")
		}
	default:
		// A public repository on GitHub Enterprise may still require sign-in.
		rest, err = rest.WithEnterpriseURLs(baseURL.String(), baseURL.String())
		if err != nil {
			return nil, fmt.Errorf("invalid GitHub Enterprise URL")
		}
	}
	return getReleasesFromREST(rest, c.Owner, c.Repository)
}

// Search returns the public GitHub release notes between two versions.
func (c *Changelog) Search(from, to string) (result.Changelogs, error) {
	releasesID := generateCatalogID(c.URL, c.Owner, c.Repository, from, to)

	allReleases := getReleasesFromCatalog(releasesID)

	if allReleases == nil {
		log.Debugf("Changelog releases not detected locally, checking online")

		var err error
		allReleases, err = c.getReleases()
		if err != nil {
			return nil, fmt.Errorf("fetching GitHub releases: %w", err)
		}
	}

	switch c.VersionFilter.Kind {
	case version.SEMVERVERSIONKIND:
		sortReleasesBySemver(&allReleases)
	case "":
		if isSemverDetected(from, to) {
			sortReleasesBySemver(&allReleases)
		}
	default:
		log.Debugf("version filter of kind %q not supported. Feel free to open an issue explaining your need", c.VersionFilter.Kind)
	}

	if allReleases != nil {
		if Catalog == nil {
			Catalog = make(map[string][]*github.RepositoryRelease)
		}
		// Unfiltered, since filtering leaves out "from" and could not run again.
		Catalog[releasesID] = allReleases
	}

	return convertToChangelog(filterReleases(allReleases, from, to)), nil
}

// filterReleases filters releases between two versions
func filterReleases(allReleases []*github.RepositoryRelease, from, to string) []*github.RepositoryRelease {

	if from == "" && to == "" {
		return allReleases
	}

	var filteredReleases []*github.RepositoryRelease

	foundFrom := false
	foundTo := false

	for _, release := range allReleases {
		if from != "" && vprefix.Equal(release.GetTagName(), from) {
			// The old version's notes are already deployed, so keep them only
			// when "from" is also "to", or is reached first (a downgrade).
			if !foundTo {
				filteredReleases = append(filteredReleases, release)
			}
			foundFrom = true
			break
		}

		if to != "" && vprefix.Equal(release.GetTagName(), to) {
			foundTo = true
		}

		if foundTo {
			filteredReleases = append(filteredReleases, release)
		}
	}

	if len(filteredReleases) == 0 {
		return nil
	}

	if from != "" && !foundFrom {
		log.Debugf("GitHub release version %q not found so I only return the latest release", from)
		return filteredReleases[0:1]
	}

	return filteredReleases
}

// convertToChangelog converts a list of github.RepositoryRelease to a list of result.Changelog
// so we can use it from Updatecli
func convertToChangelog(releases []*github.RepositoryRelease) []result.Changelog {
	var changelogs result.Changelogs

	for _, release := range releases {
		changelog := result.Changelog{
			Title:       release.GetTagName(),
			Body:        release.GetBody(),
			PublishedAt: release.GetPublishedAt().String(),
			URL:         *release.HTMLURL,
		}
		changelogs = append(changelogs, changelog)
	}

	return changelogs
}
