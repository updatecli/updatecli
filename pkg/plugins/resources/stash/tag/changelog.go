package tag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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
		tag, err := g.findTag(ctx, name)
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
		if tag != "" {
			return tag
		}
	}
	return ""
}

func (g *Stash) findTag(ctx context.Context, name string) (string, error) {
	query := url.Values{"filterText": {name}}
	path := fmt.Sprintf("rest/api/1.0/projects/%s/repos/%s/tags?%s",
		url.PathEscape(g.spec.Owner), url.PathEscape(g.spec.Repository), query.Encode())
	res, err := (*scm.Client)(g.client).Do(ctx, &scm.Request{
		Method: http.MethodGet,
		Path:   path,
		Header: map[string][]string{
			"Accept":            {"application/json"},
			"x-atlassian-token": {"no-check"},
		},
	})
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	if res.Status == http.StatusNotFound {
		return "", scm.ErrNotFound
	}
	if res.Status >= 300 {
		return "", fmt.Errorf("bitbucket server: http status %d", res.Status)
	}

	var page struct {
		Values []struct {
			DisplayID string `json:"displayId"`
		} `json:"values"`
	}
	if err := json.NewDecoder(res.Body).Decode(&page); err != nil {
		return "", err
	}
	for _, tag := range page.Values {
		if tag.DisplayID == name {
			return name, nil
		}
	}
	return "", scm.ErrNotFound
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
