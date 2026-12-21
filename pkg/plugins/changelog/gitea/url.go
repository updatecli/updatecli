package gitea

import (
	"net/url"
	"slices"
	"strings"
)

var (
	// knownHosts lists public forges that serve the Gitea releases API.
	// Only these hosts are recognized from artifact metadata, since an
	// unknown host cannot be told apart from another forge without a request.
	knownHosts = []string{"codeberg.org", "gitea.com"}
)

// IsKnownHost reports whether host is a public Gitea compatible forge.
func IsKnownHost(host string) bool {
	return slices.Contains(knownHosts, strings.ToLower(host))
}

// EscapePathSegments escapes each part of a slash separated path and keeps the
// slashes, as Gitea expects in tag links such as releases/tag/release/v1.1.0.
func EscapePathSegments(p string) string {
	segments := strings.Split(p, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}
