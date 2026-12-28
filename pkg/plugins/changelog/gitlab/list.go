package gitlab

import (
	"context"
	"fmt"
	"time"

	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/client"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const (
	// releasesPerPage is the largest page size the GitLab API accepts, which keeps the
	// number of requests down on projects with a long release history.
	releasesPerPage = 100
	// releasesRequestTimeout bounds each page request rather than the whole listing,
	// so a project with many releases is not cut short by a single deadline. It
	// leaves room for the longest wait the retry client allows, such as a rate
	// limit's Retry-After, so those waits end in a retry rather than a timeout.
	releasesRequestTimeout = httpclient.MaxRetryWait + 30*time.Second
)

// ListReleases returns every published release of a project, newest first.
// Upcoming releases, whose release date is still in the future, are left out.
func ListReleases(c client.Client, project string) ([]*gitlab.Release, error) {
	var results []*gitlab.Release

	// GitLab paginates from page 1, so starting anywhere else fetches the first page twice.
	page := int64(1)
	for {
		opt := &gitlab.ListReleasesOptions{ListOptions: gitlab.ListOptions{Page: page, PerPage: releasesPerPage}}

		ctx, cancel := context.WithTimeout(context.Background(), releasesRequestTimeout)
		releases, resp, err := c.Releases.ListReleases(project, opt, gitlab.WithContext(ctx))
		cancel()

		if err != nil {
			return nil, err
		}

		if resp.StatusCode > 400 {
			log.Debugf("GitLab Api Response:\n%+v", resp)
		}

		for _, release := range releases {
			if release != nil && !release.UpcomingRelease {
				results = append(results, release)
			}
		}
		if resp.NextPage == 0 {
			return results, nil
		}
		if resp.NextPage <= page {
			return nil, fmt.Errorf("GitLab release pagination did not advance past page %d", page)
		}
		page = resp.NextPage
	}
}

// ReleaseDate returns the date at which a release became public, and whether GitLab
// reported one. The release date is left empty for a release created without one, so
// the creation date is used as a fallback.
func ReleaseDate(r *gitlab.Release) (time.Time, bool) {
	if r.ReleasedAt != nil && !r.ReleasedAt.IsZero() {
		return *r.ReleasedAt, true
	}
	if r.CreatedAt != nil && !r.CreatedAt.IsZero() {
		return *r.CreatedAt, true
	}
	return time.Time{}, false
}
