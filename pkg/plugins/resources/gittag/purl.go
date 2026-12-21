package gittag

import (
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the git repository set by "url", so a git tag and
// a release of the same repository report the same identity.
//
// Without "url", the repository comes from the scm, see PurlFromSCM, or from a local
// path, which identifies no package. A "path" also wins over "url": the tags are read
// from the path, so no purl is reported then either.
func (gt *GitTag) Purl() (string, error) {
	repoURL := strings.TrimSpace(gt.spec.URL)
	if repoURL == "" || strings.TrimSpace(gt.spec.Path) != "" {
		return "", nil
	}

	return purl.FromRepoURL(repoURL)
}

// PurlFromSCM returns the package URL of the scm repository the resource reads when
// its spec sets neither "url" nor "path".
func (gt *GitTag) PurlFromSCM(scmURL string) (string, error) {
	if strings.TrimSpace(gt.spec.URL) != "" || strings.TrimSpace(gt.spec.Path) != "" {
		return gt.Purl()
	}

	return purl.FromRepoURL(scmURL)
}
