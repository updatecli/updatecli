package policy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/registry"
	"github.com/updatecli/updatecli/pkg/core/result"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/markdown"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
)

const (
	// maxChangelogSize is the largest changelog Updatecli downloads, in bytes. The URL comes
	// from whoever published the policy, so the download must be bounded.
	maxChangelogSize int64 = 5 << 20
)

var (
	// changelogTimeout bounds the whole changelog download, response headers and body included,
	// so an unresponsive server can't hold up the pipeline after its target ran.
	changelogTimeout = 30 * time.Second
)

// Changelog returns the changelog of the versions after "from" up to "to", read from the markdown
// file the changelog annotation of the "to" version links to, as "updatecli manifest push" sets
// it from the policy metadata. It returns nil if none could be found.
func (p *Policy) Changelog(from, to string) *result.Changelogs {
	toVersion := oci.SplitVersion(to)
	if toVersion == "" {
		log.Debugf("no version to retrieve the changelog of the policy %s", p.spec.Name)
		return nil
	}

	// With a digest, read the manifest the target pinned, even if the tag moved since.
	m, err := p.getManifest(toVersion, oci.SplitDigest(to))
	if err != nil {
		log.Debugf("no changelog for the policy %s:%s: %v", p.spec.Name, toVersion, err)
		return nil
	}

	changelogURL, err := getChangelogURL(m.Annotations)
	if err != nil {
		log.Debugf("no changelog for the policy %s:%s: %v", p.spec.Name, toVersion, err)
		return nil
	}

	data, err := fetchChangelog(changelogURL)
	if err != nil {
		log.Debugf("retrieving the changelog of the policy %s:%s: %v", p.spec.Name, toVersion, err)
		return nil
	}

	sections, err := markdown.ParseMarkdown(data)
	if err != nil {
		log.Debugf("unable to parse changelog: %v", err)
		return nil
	}

	changelogs := result.Changelogs{}
	for _, title := range selectVersions(sections.Titles(), oci.SplitVersion(from), toVersion) {
		body := sections.GetSectionAsMarkdown(title)
		if body == "" {
			continue
		}
		changelogs = append(changelogs, result.Changelog{
			Title: title,
			Body:  body,
			URL:   changelogURL.String(),
		})
	}

	if len(changelogs) == 0 {
		log.Debugf("no changelog found for the policy %s:%s", p.spec.Name, toVersion)
		return nil
	}

	return &changelogs
}

// getChangelogURL returns the URL of the markdown changelog from the manifest annotations,
// reading the annotation the policies published before Updatecli used its own namespace set.
func getChangelogURL(annotations map[string]string) (*url.URL, error) {
	changelog := annotations[registry.PolicyChangelogAnnotation]
	if changelog == "" {
		changelog = annotations[registry.LegacyPolicyChangelogAnnotation]
	}
	if changelog == "" {
		return nil, fmt.Errorf("no %s annotation", registry.PolicyChangelogAnnotation)
	}

	changelogURL, err := url.Parse(changelog)
	if err != nil {
		return nil, fmt.Errorf("parse changelog URL: %w", err)
	}

	if changelogURL.Scheme != "http" && changelogURL.Scheme != "https" {
		return nil, fmt.Errorf("changelog %q isn't an HTTP or HTTPS URL", changelog)
	}

	if !strings.HasSuffix(changelogURL.Path, ".md") {
		return nil, fmt.Errorf("changelog %q isn't a markdown file", changelog)
	}

	// Point forge file pages to their raw content so the markdown can be parsed, for example
	// "https://github.com/updatecli/policies/tree/main/updatecli/policies/updatecli/autodiscovery/CHANGELOG.md"
	// becomes
	// "https://github.com/updatecli/policies/blob/main/updatecli/policies/updatecli/autodiscovery/CHANGELOG.md?raw=true"
	if changelogURL.Host == "github.com" {
		redirectToGitHubRawContent(changelogURL)
	}

	if giteaChangelog.IsKnownHost(changelogURL.Hostname()) {
		redirectToGiteaRawContent(changelogURL)
	}

	return changelogURL, nil
}

// fetchChangelog returns the content of the changelog at u, within changelogTimeout.
func fetchChangelog(u *url.URL) ([]byte, error) {
	// The context stays alive until the body is read, so the deadline covers the read too.
	ctx, cancel := context.WithTimeout(context.Background(), changelogTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := httpclient.NewRetryClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	content, err := io.ReadAll(io.LimitReader(resp.Body, maxChangelogSize+1))
	if err != nil {
		return nil, err
	}

	if int64(len(content)) > maxChangelogSize {
		return nil, fmt.Errorf("changelog larger than %d bytes", maxChangelogSize)
	}

	return content, nil
}

// selectVersions returns the titles, in their order, of the versions after "from" up to "to".
// When "from" or "to" isn't a version, or no version is between them, only the title matching
// "to" is returned.
func selectVersions(titles []string, from, to string) []string {
	toVersion, errTo := semver.NewVersion(to)
	fromVersion, errFrom := semver.NewVersion(from)

	matchesTo := func(title string) bool {
		if title == to {
			return true
		}
		v, err := semver.NewVersion(title)
		return errTo == nil && err == nil && v.Equal(toVersion)
	}

	selected := []string{}

	if errTo == nil && errFrom == nil {
		for _, title := range titles {
			v, err := semver.NewVersion(title)
			if err != nil {
				continue
			}
			if v.GreaterThan(fromVersion) && !v.GreaterThan(toVersion) {
				selected = append(selected, title)
			}
		}
	}

	if len(selected) == 0 {
		for _, title := range titles {
			if matchesTo(title) {
				return []string{title}
			}
		}
		log.Debugf("version %q not found in changelog versions %v", to, titles)
	}

	return selected
}

// redirectToGitHubRawContent tries to redirect a github url to its associated file raw content
func redirectToGitHubRawContent(u *url.URL) {
	beforePath := u.Path
	s := strings.Split(u.Path, "/")
	if len(s) > 3 && s[3] == "tree" {
		s[3] = "blob"
		u.Path = strings.Join(s, "/")
	}

	if u.Query().Get("raw") == "" {
		query := u.Query()
		query.Set("raw", "true")
		u.RawQuery = query.Encode()
	}

	if beforePath != u.Path {
		log.Debugf("Redirecting %s to %s", beforePath, u.Path)
	}
}

// redirectToGiteaRawContent rewrites a Gitea or Forgejo file page URL, such as
// https://codeberg.org/owner/repo/src/branch/main/CHANGELOG.md, to the URL of
// its raw content, https://codeberg.org/owner/repo/raw/branch/main/CHANGELOG.md.
func redirectToGiteaRawContent(u *url.URL) {
	s := strings.Split(u.Path, "/")
	if len(s) > 3 && s[3] == "src" {
		beforePath := u.Path
		s[3] = "raw"
		u.Path = strings.Join(s, "/")
		log.Debugf("Redirecting %s to %s", beforePath, u.Path)
	}
}
