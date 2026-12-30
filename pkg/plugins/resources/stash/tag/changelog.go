package tag

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/drone/go-scm/scm"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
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
	alternate := strings.TrimPrefix(version, "v")
	if alternate == version {
		alternate = "v" + version
	}

	for _, name := range []string{version, alternate} {
		if name == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		ref, _, err := g.client.Git.FindTag(ctx, strings.Join([]string{g.spec.Owner, g.spec.Repository}, "/"), name)
		cancel()
		if errors.Is(err, scm.ErrNotFound) {
			continue
		}
		if err != nil {
			message := err.Error()
			if g.spec.URL != "" {
				message = strings.ReplaceAll(message, g.spec.URL, redact.URL(g.spec.URL))
			}
			log.Debugf("failed to resolve previous Bitbucket tag %q: %s", name, message)
			return ""
		}
		if ref != nil && ref.Name == name {
			return ref.Name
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
