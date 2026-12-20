package gitcommit

import (
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the git repository set by "url", so a git tag and
// a release of the same repository report the same identity.
//
// Without "url", the repository comes from the scm, see PurlFromSCM, or from a local
// path, which identifies no package.
func (gc *GitCommit) Purl() (string, error) {
	repoURL := strings.TrimSpace(gc.spec.URL)
	if repoURL == "" {
		return "", nil
	}

	return purl.FromRepoURL(repoURL)
}

// PurlFromSCM returns the package URL of the scm repository the resource reads when
// its spec sets neither "url" nor "path".
func (gc *GitCommit) PurlFromSCM(scmURL string) (string, error) {
	if strings.TrimSpace(gc.spec.URL) != "" || strings.TrimSpace(gc.spec.Path) != "" {
		return gc.Purl()
	}

	return purl.FromRepoURL(scmURL)
}
