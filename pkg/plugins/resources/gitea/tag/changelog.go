package tag

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
)

// Changelog returns the release notes of the releases matching the tags between two versions.
// When none of those tags has a release, it returns a link to the new tag.
func (g *Gitea) Changelog(from, to string) *result.Changelogs {
	changelog := giteaChangelog.Changelog{
		URL:           g.spec.URL,
		Owner:         g.spec.Owner,
		Repository:    g.spec.Repository,
		Token:         g.spec.Token,
		VersionFilter: g.versionFilter,
	}

	changelogs, err := changelog.Search(from, to)
	if err != nil {
		log.Debugf("failed to retrieve Gitea release notes for tag %q: %s", to, err)
	}
	if len(changelogs) > 0 {
		return &changelogs
	}

	return g.tagChangelog(to)
}

// tagChangelog returns a single entry linking to the tag page, or nil if it can't be built.
func (g *Gitea) tagChangelog(tag string) *result.Changelogs {
	if tag == "" {
		return nil
	}

	baseURL, err := url.Parse(g.spec.URL)
	if err != nil || baseURL.Host == "" {
		log.Debugf("failed to build Gitea tag URL from %q: %v", g.spec.URL, err)
		return nil
	}
	baseURL.User = nil

	return &result.Changelogs{
		{
			Title: tag,
			URL: fmt.Sprintf("%s/%s/%s/src/tag/%s",
				strings.TrimRight(baseURL.String(), "/"),
				url.PathEscape(g.spec.Owner),
				url.PathEscape(g.spec.Repository),
				url.PathEscape(tag),
			),
		},
	}
}
