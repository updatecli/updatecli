package changelog

import (
	"context"
	"fmt"
	"time"

	"github.com/google/go-github/v69/github"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
)

// releasesRequestTimeout bounds each page request of the release listing,
// retries and their waits included. It leaves room for the longest wait the
// retry client allows, such as a secondary rate limit's Retry-After, so those
// waits end in a retry rather than a timeout. It bounds one page, not the
// whole lookup, which takes one request per page of releases.
const releasesRequestTimeout = httpclient.MaxRetryWait + 30*time.Second

// getReleasesFromAPI returns a list of releases,
// which does not include regular Git tags that have not been associated with a release.
func getReleasesFromAPI(client *github.Client, owner, repository string) (allReleases []*github.RepositoryRelease, err error) {

	opt := github.ListOptions{
		PerPage: 100,
	}

	for {
		ctx, cancel := context.WithTimeout(context.Background(), releasesRequestTimeout)
		releases, resp, err := client.Repositories.ListReleases(
			ctx,
			owner,
			repository,
			&opt)
		cancel()

		if err != nil {

			if _, ok := err.(*github.RateLimitError); ok {
				return nil, fmt.Errorf("GitHub rate limit reached")
			}

			// In addition to these rate limits, GitHub imposes a secondary rate limit on all API clients.
			// This rate limit prevents clients from making too many concurrent requests.
			if _, ok := err.(*github.AbuseRateLimitError); ok {
				return nil, fmt.Errorf("secondary rate limit reached")
			}
			return nil, fmt.Errorf("listing GitHub releases: %w", err)
		}

		allReleases = append(allReleases, releases...)
		if resp.NextPage == 0 {
			log.Debugf("GitHub Api limit: %q", resp.Rate.String())
			return allReleases, nil
		}

		opt.Page = resp.NextPage
	}
}
