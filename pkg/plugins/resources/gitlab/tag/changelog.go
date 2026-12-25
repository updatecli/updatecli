package tag

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	gitlabChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitlab"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/vprefix"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// Changelog returns the release notes of the releases matching the tags between two versions.
// When the new tag has no release, it returns the tag message, or a link to the tag if it has none.
func (g *Gitlab) Changelog(from, to string) *result.Changelogs {
	if to == "" {
		return nil
	}

	changelog := gitlabChangelog.Changelog{
		URL:           g.spec.URL,
		Project:       g.getPID(),
		Token:         g.spec.Token,
		VersionFilter: g.versionFilter,
	}

	changelogs, err := changelog.Search(from, to)
	if err != nil {
		// Errors from the client can quote the configured URL, credentials included.
		log.Debugf("failed to retrieve GitLab release notes for tag %q: %s",
			to, strings.ReplaceAll(err.Error(), g.spec.URL, redact.URL(g.spec.URL)))
	}
	// Release notes that don't include the target tag would describe an older
	// version, e.g. when releases weren't created in version order. Tags come
	// straight from the repository, so compare them as is.
	hasTo := func(c result.Changelog) bool { return c.Title == to }
	if slices.ContainsFunc(changelogs, hasTo) {
		return &changelogs
	}

	// A downgrade only selects the release of "from", so look up the release of
	// "to" on its own before falling back to the tag. The releases are cached.
	var own result.Changelogs
	if err == nil {
		own, _ = changelog.Search("", to)
		if slices.ContainsFunc(own, hasTo) {
			return &own
		}
	}

	// Both searches match releases by version, so "v1.0.0" can stand in for
	// "1.0.0". Ask for the release of the exact tag before using the tag itself.
	if release := g.releaseChangelog(to); release != nil {
		return release
	}

	// Without a release for the exact tag, a release of the same version is
	// still a better description than the tag. Keep the whole range when it
	// reaches that release, so "1.2.0" lists the same notes as "v1.2.0".
	sameVersion := func(c result.Changelog) bool { return vprefix.Equal(c.Title, to) }
	if slices.ContainsFunc(changelogs, sameVersion) {
		return &changelogs
	}
	if len(own) > 0 {
		return &own
	}

	return g.tagChangelog(to)
}

// releaseChangelog returns the release notes of the release named after the tag,
// or nil if there is no such release.
func (g *Gitlab) releaseChangelog(tag string) *result.Changelogs {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	r, _, err := g.client.Releases.GetRelease(g.getPID(), tag, gitlab.WithContext(ctx))
	// Upcoming releases are left out of the release search too.
	if err != nil || r == nil || r.TagName != tag || r.UpcomingRelease {
		if err != nil {
			log.Debugf("failed to retrieve GitLab release %q: %s",
				tag, strings.ReplaceAll(err.Error(), g.spec.URL, redact.URL(g.spec.URL)))
		}
		return nil
	}

	entry := result.Changelog{Title: r.TagName, Body: r.Description, URL: r.Links.Self}
	if date, ok := gitlabChangelog.ReleaseDate(r); ok {
		entry.PublishedAt = date.String()
	}
	return &result.Changelogs{entry}
}

// tagChangelog returns a single entry for the tag, carrying its message when it is
// an annotated tag, or nil if no tag URL can be built.
func (g *Gitlab) tagChangelog(tag string) *result.Changelogs {
	tagURL, ok := g.tagURL(tag)
	if !ok {
		return nil
	}

	entry := result.Changelog{
		Title: tag,
		// Pull request bodies only show Title and Body, so put the link there too.
		Body: fmt.Sprintf("No release notes found for tag %q, see %s", tag, tagURL),
		URL:  tagURL,
	}

	if t := g.getTag(tag); t != nil {
		if message := strings.TrimSpace(t.Message); message != "" {
			entry.Body = message
		}
		if date, ok := tagDate(t); ok {
			entry.PublishedAt = date.String()
		}
	}

	return &result.Changelogs{entry}
}

// getTag returns the tag from the GitLab API, or nil if it can't be retrieved.
func (g *Gitlab) getTag(name string) *gitlab.Tag {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	t, _, err := g.client.Tags.GetTag(g.getPID(), name, gitlab.WithContext(ctx))
	if err != nil {
		log.Debugf("failed to retrieve GitLab tag %q: %s",
			name, strings.ReplaceAll(err.Error(), g.spec.URL, redact.URL(g.spec.URL)))
		return nil
	}
	return t
}

// tagURL returns the web page of a tag, without credentials, query or fragment.
func (g *Gitlab) tagURL(tag string) (string, bool) {
	baseURL, err := url.Parse(client.EnsureValidURL(g.spec.URL))
	if err != nil || baseURL.Host == "" {
		// The parse error quotes the raw URL, credentials included, so leave it out.
		log.Debugf("failed to build GitLab tag URL from %q", redact.URL(g.spec.URL))
		return "", false
	}
	// Drop credentials, query and fragment first, so that an API path followed
	// by a query is still recognized and stripped.
	baseURL.User = nil
	baseURL.RawQuery = ""
	baseURL.ForceQuery = false
	baseURL.Fragment = ""
	baseURL.RawFragment = ""

	return fmt.Sprintf("%s/%s/-/tags/%s",
		strings.TrimRight(client.InstanceURL(baseURL.String()), "/"),
		escapePathSegments(g.getPID()),
		escapePathSegments(tag),
	), true
}

// escapePathSegments escapes each segment of a slash separated path, so that
// subgroups and tags such as "release/v1.0.0" keep their slashes.
func escapePathSegments(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return strings.Join(segments, "/")
}
