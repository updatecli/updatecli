package tag

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/vprefix"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

// Changelog returns a link to the changes between two tags, or to the tag itself.
func (g *Stash) Changelog(from, to string) *result.Changelogs {
	if to == "" {
		return nil
	}

	link := g.tagURL(to)
	if from != "" && from != to {
		if previous := g.resolveTag(from); previous != "" && previous != to {
			link = g.compareURL(previous, to)
		}
	}
	if link == "" {
		return nil
	}

	return &result.Changelogs{{
		Title: to,
		// Pull request bodies only show Title and Body, so put the link there too.
		Body: fmt.Sprintf("No release notes found for tag %q, see %s", to, link),
		URL:  link,
	}}
}

func (g *Stash) resolveTag(version string) string {
	tags, err := g.SearchTags()
	if err != nil {
		message := err.Error()
		if g.spec.URL != "" {
			message = strings.ReplaceAll(message, g.spec.URL, redact.URL(g.spec.URL))
		}
		log.Debugf("failed to resolve previous Bitbucket tag %q: %s", version, message)
		return ""
	}

	for _, tag := range tags {
		if vprefix.Equal(tag, version) {
			return tag
		}
	}
	return ""
}

func (g *Stash) compareURL(from, to string) string {
	query := url.Values{
		"sourceBranch": {"refs/tags/" + to},
		"targetBranch": {"refs/tags/" + from},
	}
	return g.repoWebURL("compare/commits", query)
}

func (g *Stash) tagURL(tag string) string {
	return g.repoWebURL("browse", url.Values{"at": {"refs/tags/" + tag}})
}

func (g *Stash) repoWebURL(page string, query url.Values) string {
	baseURL, err := url.Parse(g.spec.URL)
	if err != nil || baseURL.Host == "" {
		return ""
	}

	baseURL.User = nil
	baseURL.Path = strings.TrimRight(baseURL.Path, "/") +
		fmt.Sprintf("/projects/%s/repos/%s/%s", g.spec.Owner, g.spec.Repository, page)
	baseURL.RawPath = ""
	baseURL.RawQuery = query.Encode()
	baseURL.ForceQuery = false
	baseURL.Fragment = ""
	baseURL.RawFragment = ""
	return baseURL.String()
}
