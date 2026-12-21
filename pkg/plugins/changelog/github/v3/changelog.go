package changelog

import (
	"fmt"

	"github.com/google/go-github/v69/github"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	releaseselect "github.com/updatecli/updatecli/pkg/plugins/internal/changelog"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"

	"github.com/updatecli/updatecli/pkg/plugins/scms/github/token"
)

type Changelog struct {
	URL           string
	Owner         string
	Repository    string
	Token         string
	VersionFilter version.Filter
}

// Search returns a list of changelogs, retrieved from a GitHub api, between two versions
func (c *Changelog) Search(from, to string) (result.Changelogs, error) {

	var err error

	// Updatecli's HTTP client brings proxy settings, retries on rate limits and
	// server errors, and tracing. The release list is cached per run by the
	// catalog, so the HTTP cache wouldn't save requests. Its dial and TLS
	// handshake timeouts keep a stalled server from blocking the lookup.
	client := github.NewClient(httpclient.NewBoundedUncachedRetryClient())
	client.UserAgent = httpclient.UserAgent()

	// No need to retrieve authToken from environment variable as
	// normally this should be already done from a different place
	// in the code and provided to this struct.
	authToken := c.Token

	if authToken == "" {
		// We first try to get a token source from the environment variable
		_, tokenSource, err := token.GetTokenSourceFromEnv()
		if err != nil {
			log.Debugf("no GitHub token found in environment variables: %s", err)
		}

		if tokenSource == nil {
			// We fallback to the GITHUB_TOKEN environment variable if no other token source could be found
			_, tokenSource = token.GetFallbackTokenSourceFromEnv()
			if tokenSource != nil {
				log.Debugf("using GitHub token from environment variable")
			}
		}

		if tokenSource != nil {
			authToken, err = token.GetAccessToken(tokenSource)
			if err != nil {
				return nil, fmt.Errorf("failed to get access token from token source: %w", err)
			}
			log.Debugf("using GitHub token from environment variable")
		} else {
			log.Debugln("no GitHub token defined, please provide a GitHub token via the setting `token` or one of the environment variable UPDATECLI_GITHUB_TOKEN or GITHUB_TOKEN.")
		}
	}

	if authToken != "" {
		client = client.WithAuthToken(authToken)
	}

	if c.URL != "" {
		client, err = client.WithEnterpriseURLs(c.URL, c.URL)
		if err != nil {
			return nil, fmt.Errorf("configure enterprise url: %w", err)
		}
	}

	releasesID := generateCatalogID(c.URL, c.Owner, c.Repository, from, to)

	allReleases := getReleasesFromCatalog(releasesID)

	if allReleases == nil {
		log.Debugf("Changelog releases not detected locally, checking online")

		allReleases, err = getReleasesFromAPI(client, c.Owner, c.Repository)
		if err != nil {
			return nil, fmt.Errorf("fetching GitHub releases: %w", err)
		}
	}

	if allReleases != nil {
		if Catalog == nil {
			Catalog = make(map[string][]*github.RepositoryRelease)
		}
		Catalog[releasesID] = allReleases
	}

	// The selection is shared with the other forges, so that the same versions
	// give the same range of release notes wherever a project is hosted.
	selected := releaseselect.SelectReleases(allReleases, (*github.RepositoryRelease).GetTagName, c.VersionFilter, from, to)

	return convertToChangelog(selected), nil
}

func convertToChangelog(releases []*github.RepositoryRelease) []result.Changelog {
	var changelogs result.Changelogs

	for _, release := range releases {
		changelog := result.Changelog{
			Title:       release.GetTagName(),
			Body:        release.GetBody(),
			PublishedAt: release.GetPublishedAt().String(),
			URL:         release.GetHTMLURL(),
		}
		changelogs = append(changelogs, changelog)
	}

	return changelogs
}
