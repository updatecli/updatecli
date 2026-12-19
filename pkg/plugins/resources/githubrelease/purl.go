package githubrelease

import (
	"errors"
	"net/url"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

const (
	// githubHost is the host of the public GitHub service.
	githubHost = "github.com"
	// githubAPIHost is the API host of the public GitHub service.
	githubAPIHost = "api.github.com"
)

// Purl returns the package URL of the GitHub repository, so a release and a git tag
// of the same repository report the same identity.
func (g *GitHubRelease) Purl() (string, error) {
	baseURL, err := webBaseURL(g.spec.URL)
	if err != nil {
		return "", err
	}

	return purl.FromRepo(baseURL, githubHost, g.spec.Owner, g.spec.Repository)
}

// webBaseURL returns the web URL of the GitHub instance set by the "url" setting.
// The setting may lack a scheme, as Updatecli adds "https://" itself, and may be
// set to an API URL: api.github.com means github.com, and a GitHub Enterprise API
// path such as "/api/v3" is dropped to keep the instance host. The scheme is kept, so
// the port is normalised as for a git remote of the instance.
// An empty setting means github.com.
func webBaseURL(setting string) (string, error) {
	raw := strings.TrimSpace(setting)
	if raw == "" {
		return "", nil
	}

	if !strings.HasPrefix(raw, "https://") && !strings.HasPrefix(raw, "http://") {
		raw = "https://" + raw
	}

	// The url is never quoted in errors, as it may carry credentials, and one hiding
	// credentials outside its userinfo is refused, as its host is part of a token.
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || purl.HidesCredentials(u) {
		return "", errors.New("parsing the GitHub url")
	}

	host := strings.ToLower(u.Host)
	if host == githubAPIHost {
		host = githubHost
	}

	return strings.ToLower(u.Scheme) + "://" + host, nil
}
