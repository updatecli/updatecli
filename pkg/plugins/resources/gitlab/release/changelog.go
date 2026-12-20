package release

import (
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	gitlabChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitlab"
)

// Changelog returns GitLab release notes for the update, newest first.
func (g *Gitlab) Changelog(from, to string) *result.Changelogs {
	if from == "" && to == "" {
		return nil
	}

	changelog := gitlabChangelog.Changelog{
		URL:           g.spec.URL,
		Project:       g.getPID(),
		Token:         g.spec.Token,
		VersionFilter: g.versionFilter,
	}

	releases, err := changelog.Search(from, to)
	if err != nil {
		log.Warningf("failed to retrieve GitLab changelog: %s", err)
		return nil
	}
	if len(releases) == 0 {
		return nil
	}
	return &releases
}
