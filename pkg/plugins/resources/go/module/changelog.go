package gomodule

import (
	"errors"
	"io"
	"net/url"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
	"golang.org/x/net/html"
)

// Changelog returns the changelog for a specific golang module, or an empty string if it couldn't find one
func (g *GoModule) Changelog(from, to string) *result.Changelogs {

	return DetectChangelogSource(g.Spec.Module, from, to, 0)

}

// DetectChangelogSource finds the release notes of a Go module on the forge
// hosting it, such as GitHub, GitLab or a known Gitea compatible host like
// Codeberg. A module path that doesn't name its repository, such as a vanity
// import path, is resolved with a go-get lookup first.
func DetectChangelogSource(module, from, to string, depth int) *result.Changelogs {

	if module == "" {
		return nil
	}

	// The module path names the repository on forges like GitHub, while on others,
	// such as GitLab with its nested groups, only the go-get lookup below tells.
	if depth == 0 {
		if releases, handled := forge.SearchModulePath(module, from, to); handled {
			return releases
		}
		return getChangelogFromProxy(module, from, to)
	}

	// The go-get lookup returned the repository URL.
	return forge.Search(module, from, to)
}

func getChangelogFromProxy(module, from, to string) *result.Changelogs {

	if module == "" {
		return nil
	}

	URL, err := url.Parse(module)
	if err != nil {
		log.Errorf("something went wrong while parsing module %q\n", err)
		return nil
	}

	if URL.Scheme == "" {
		URL.Scheme = "https"
	}

	query := URL.Query()
	query.Set("go-get", "1")
	URL.RawQuery = query.Encode()

	httpClient := httpclient.NewRetryClient()

	res, err := httpClient.Get(URL.String())
	if err != nil {
		log.Errorf("something went wrong while getting go module api data %q\n", err)
		return nil
	}

	defer res.Body.Close()
	if res.StatusCode >= 400 {
		log.Errorf("something went wrong while getting go module data %q\n", err)
		return nil
	}

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil
	}

	if parsedModule := getGitRepositoryURL(string(data)); parsedModule != "" {
		return DetectChangelogSource(parsedModule, from, to, 1)
	}

	return nil
}

// getGitRepositoryURL parse a HTML content and return the golang module source git repository URL
// if it exists.
// https://go.dev/ref/mod#vcs-find
// Please note that we didn't use the xml approach as it couldn't parse the html content.
func getGitRepositoryURL(htmlContent string) string {
	var result string

	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return ""
	}

	var parseMeta func(*html.Node)
	parseMeta = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "meta" {
			var name, content string
			for _, attr := range n.Attr {
				switch attr.Key {
				case "name":
					name = attr.Val
				case "content":
					content = attr.Val
				}
			}

			if name == "go-import" {
				content = strings.ReplaceAll(content, "\n", " ")
				content = strings.TrimSpace(content)
				// We only support git repositories
				urls := strings.Split(content, " git ")

				// Only git repositories have a second part. Other VCS kinds, such as
				// "mod" or "hg", have none and are ignored.
				if len(urls) > 1 {
					result = urls[1]
				}

				return
			}
		}

		// Recursively parse child nodes
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			parseMeta(c)
		}
	}

	parseMeta(doc)

	URL, err := url.Parse(result)
	if err != nil {
		// url.Parse errors repeat the raw URL, so only their cause is logged.
		log.Debugf("failed parsing module %q: %s", redact.URL(result), errors.Unwrap(err))
		return ""
	}

	// Remove scheme from URL
	URL.Scheme = ""
	result = strings.TrimPrefix(URL.String(), "//")

	return result
}
