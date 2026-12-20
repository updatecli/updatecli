package forge

import (
	"net/url"
	"strings"
)

// Repository is a repository location parsed from one of the forms projects
// use to point at their sources.
type Repository struct {
	// Host is the forge host name, lowercased, such as "github.com".
	Host string
	// Segments holds the path after the host, without a ".git" suffix or empty
	// segments. It may go past the repository, such as "owner/repo/tree/main" or a
	// Go module path such as "owner/repo/v2".
	Segments []string
}

// BaseURL returns the forge URL, such as "https://github.com".
func (r Repository) BaseURL() string {
	return "https://" + r.Host
}

// ParseRepository parses the repository locations found in package metadata:
//
//   - https://github.com/owner/repo, with or without a trailing path or ".git"
//   - git+https://github.com/owner/repo.git and git+ssh://git@github.com/owner/repo.git
//   - git@github.com:owner/repo.git
//   - github.com/owner/repo, as in a Go module path
func ParseRepository(raw string) (Repository, bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "git+")

	var host, path string
	switch {
	case strings.Contains(raw, "://"):
		u, err := url.Parse(raw)
		if err != nil {
			return Repository{}, false
		}
		host, path = u.Hostname(), u.Path
	case strings.HasPrefix(raw, "git@"):
		var found bool
		host, path, found = strings.Cut(strings.TrimPrefix(raw, "git@"), ":")
		if !found {
			return Repository{}, false
		}
	default:
		host, path, _ = strings.Cut(raw, "/")
		// A path without a scheme may still carry a query or a fragment.
		path, _, _ = strings.Cut(path, "?")
		path, _, _ = strings.Cut(path, "#")
	}

	host = strings.ToLower(host)
	if host == "" {
		return Repository{}, false
	}

	var segments []string
	for segment := range strings.SplitSeq(path, "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	if len(segments) > 0 {
		last := len(segments) - 1
		segments[last] = strings.TrimSuffix(segments[last], ".git")
		if segments[last] == "" {
			segments = segments[:last]
		}
	}

	return Repository{Host: host, Segments: segments}, true
}
