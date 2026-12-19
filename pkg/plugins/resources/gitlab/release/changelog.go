package release

import (
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/internal/changelog"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// Changelog returns GitLab release notes for the update, newest first.
func (g *Gitlab) Changelog(from, to string) *result.Changelogs {
	if from == "" && to == "" {
		return nil
	}

	var releases result.Changelogs
	err := g.forEachRelease(func(r *gitlab.Release) {
		entry := result.Changelog{Title: r.TagName, Body: r.Description, URL: r.Links.Self}
		if date, ok := releaseDate(r); ok {
			entry.PublishedAt = date.String()
		}
		releases = append(releases, entry)
	})
	if err != nil {
		log.Debugf("failed to retrieve GitLab changelog: %s", err)
		return nil
	}

	releases = changelog.SelectReleases(releases, func(r result.Changelog) string { return r.Title }, g.versionFilter, from, to)
	if len(releases) == 0 {
		return nil
	}
	return &releases
}
