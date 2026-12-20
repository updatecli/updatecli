package changelog

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/go-github/v69/github"
	"github.com/shurcooL/githubv4"
	"github.com/updatecli/updatecli/pkg/core/log"
)

type releasesQuery struct {
	Repository struct {
		Visibility githubv4.RepositoryVisibility
		Releases   struct {
			Nodes []struct {
				TagName     string
				Description string
				URL         string
				IsDraft     bool
				PublishedAt githubv4.DateTime
			}
			PageInfo struct {
				HasNextPage bool
				EndCursor   githubv4.String
			}
		} `graphql:"releases(first: 100, after: $after, orderBy: {field: CREATED_AT, direction: DESC})"`
	} `graphql:"repository(owner: $owner, name: $repository)"`
}

// getReleasesFromGraphQL checks visibility with each page of releases so we can use
// the authenticated GitHub.com API without publishing private release notes.
func getReleasesFromGraphQL(c *githubv4.Client, owner, repository string) ([]*github.RepositoryRelease, error) {
	var after *githubv4.String
	variables := map[string]interface{}{
		"owner":      githubv4.String(owner),
		"repository": githubv4.String(repository),
	}
	var releases []*github.RepositoryRelease
	for {
		var query releasesQuery
		variables["after"] = after
		if err := c.Query(context.Background(), &query, variables); err != nil {
			return nil, err
		}
		if query.Repository.Visibility != githubv4.RepositoryVisibilityPublic {
			return nil, nil
		}
		page := query.Repository.Releases
		for _, node := range page.Nodes {
			if node.IsDraft {
				continue
			}
			releases = append(releases, &github.RepositoryRelease{
				TagName:     &node.TagName,
				Body:        &node.Description,
				HTMLURL:     &node.URL,
				PublishedAt: &github.Timestamp{Time: node.PublishedAt.Time},
			})
		}
		if !page.PageInfo.HasNextPage {
			return releases, nil
		}
		cursor := page.PageInfo.EndCursor
		if cursor == "" || (after != nil && cursor == *after) {
			return nil, fmt.Errorf("GitHub release pagination did not advance")
		}
		after = &cursor
	}
}

// getReleasesFromREST lists releases anonymously.
func getReleasesFromREST(client *github.Client, owner, repository string) (allReleases []*github.RepositoryRelease, err error) {

	ctx := context.Background()

	opt := github.ListOptions{
		PerPage: 100,
	}

	for {
		releases, resp, err := client.Repositories.ListReleases(
			ctx,
			owner,
			repository,
			&opt)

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
			return slices.DeleteFunc(allReleases, (*github.RepositoryRelease).GetDraft), nil
		}

		opt.Page = resp.NextPage
	}
}
