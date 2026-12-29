package tag

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

// Changelog returns the release notes of the releases matching the tags between two versions.
// When the new tag has no release, it returns a link to the new tag.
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
		// Errors from the client can quote the configured URL, credentials included.
		log.Debugf("failed to retrieve Gitea release notes for tag %q: %s",
			to, strings.ReplaceAll(err.Error(), g.spec.URL, redact.URL(g.spec.URL)))
	}
	// Release notes that don't include the target tag would describe an older
	// version, e.g. when releases weren't created in version order. Tags come
	// straight from the repository, so compare them as is.
	if slices.ContainsFunc(changelogs, func(c result.Changelog) bool { return c.Title == to }) {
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
		// The parse error quotes the raw URL, credentials included, so leave it out.
		log.Debugf("failed to build Gitea tag URL from %q", redact.URL(g.spec.URL))
		return nil
	}
	baseURL.User = nil
	// The tag path goes after the installation prefix, not into a query or fragment.
	baseURL.RawQuery = ""
	baseURL.ForceQuery = false
	baseURL.Fragment = ""
	baseURL.RawFragment = ""

	tagURL := fmt.Sprintf("%s/%s/%s/src/tag/%s",
		strings.TrimRight(baseURL.String(), "/"),
		url.PathEscape(g.spec.Owner),
		url.PathEscape(g.spec.Repository),
		giteaChangelog.EscapePathSegments(tag),
	)

	return &result.Changelogs{
		{
			Title: tag,
			// Pull request bodies only show Title and Body, so put the link there too.
			Body: fmt.Sprintf("No release notes found for tag %q, see %s", tag, tagURL),
			URL:  tagURL,
		},
	}
}
