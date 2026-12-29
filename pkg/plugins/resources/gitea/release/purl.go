package release

import (
	"errors"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Gitea repository, so a release, a tag and a
// git tag of the same repository report the same identity.
func (g *Gitea) Purl() (string, error) {
	baseURL := strings.TrimSpace(g.spec.URL)
	if baseURL == "" {
		return "", errors.New("missing Gitea url")
	}

	if !strings.Contains(baseURL, "://") {
		baseURL = "https://" + baseURL
	}

	return purl.FromRepo(baseURL, "", g.spec.Owner, g.spec.Repository)
}
