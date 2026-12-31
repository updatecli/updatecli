package jenkins

import (
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/internal/changelog"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// Changelog returns a link to the changelog of every Jenkins version after "from"
// up to and including "to", latest first.
func (j Jenkins) Changelog(from, to string) *result.Changelogs {

	_, versions, err := j.getVersions()
	if err != nil {
		log.Debugf("ignored error, searching changelogs: %s", err)
		return nil
	}

	versions = changelog.SelectReleases(versions, func(v string) string { return v }, version.Filter{}, from, to)

	// The Maven metadata lists weekly and stable releases together. The range is
	// selected first, as "from" can belong to the other line.
	var releases []string
	for _, v := range versions {
		if releaseType, err := ReleaseType(v); err == nil && releaseType == j.spec.Release {
			releases = append(releases, v)
		}
	}

	if len(releases) == 0 {
		log.Debugf("No changelog found")
		return nil
	}

	var changelogs result.Changelogs

	for _, release := range releases {
		// The /changelog/ and /changelog-stable/ pages only list recent releases,
		// while each release of both lines has its own page.
		url := fmt.Sprintf("https://www.jenkins.io/changelog/%s/", release)

		changelogs = append(changelogs, result.Changelog{
			Title: release,
			Body:  fmt.Sprintf("Jenkins changelog is available at: %s\n", url),
			URL:   url,
		})
	}

	return &changelogs

}
