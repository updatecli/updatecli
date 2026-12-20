package gitlab

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/internal/changelog"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// Changelog retrieves release notes from a GitLab instance.
type Changelog struct {
	// URL is the GitLab instance URL. It defaults to gitlab.com.
	URL string
	// Project is the full project path, such as "group/subgroup/project".
	Project string
	// Token authenticates API requests. Leave it empty for public projects.
	Token string
	// VersionFilter decides how releases are ordered between from and to
	VersionFilter version.Filter
}

// Search returns the release notes after "from" up to and including "to",
// newest first, ordered the way the version filter compares versions.
func (c *Changelog) Search(from, to string) (result.Changelogs, error) {
	if from == "" && to == "" {
		return nil, nil
	}

	releases, err := publishedReleases(c.catalogID(), to, func() ([]*gitlab.Release, error) {
		gitlabClient, err := client.New(client.Spec{URL: c.instanceURL(), Token: c.Token})
		if err != nil {
			return nil, err
		}
		return ListReleases(gitlabClient, c.Project)
	})
	if err != nil {
		return nil, fmt.Errorf("retrieving GitLab releases of %s: %w", c.Project, err)
	}

	changelogs := make(result.Changelogs, 0, len(releases))
	for _, r := range slices.Clone(releases) {
		entry := result.Changelog{Title: r.TagName, Body: r.Description, URL: r.Links.Self}
		if date, ok := ReleaseDate(r); ok {
			entry.PublishedAt = date.String()
		}
		changelogs = append(changelogs, entry)
	}

	return changelog.SelectReleases(changelogs, func(r result.Changelog) string { return r.Title }, c.VersionFilter, from, to), nil
}

// instanceURL returns the instance URL with a scheme and without the API path, so
// that "gitlab.com", "https://gitlab.com/" and "https://gitlab.com/api/v4" all name
// the same instance.
func (c *Changelog) instanceURL() string {
	return strings.TrimRight(client.InstanceURL(client.EnsureValidURL(c.URL)), "/")
}

// catalogID identifies a project in the release cache. The token is part of
// the key, hashed, so releases fetched with a user's credentials are never
// served to an anonymous lookup or to another token.
func (c *Changelog) catalogID() string {
	baseURL := c.instanceURL()
	if u, err := url.Parse(baseURL); err == nil {
		u.Host = strings.ToLower(u.Host)
		baseURL = u.String()
	}

	credential := "anonymous"
	if c.Token != "" {
		sum := sha256.Sum256([]byte(c.Token))
		credential = hex.EncodeToString(sum[:])
	}

	return strings.Join([]string{baseURL, c.Project, credential}, "|")
}
