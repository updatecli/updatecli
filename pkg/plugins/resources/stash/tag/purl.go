package tag

import (
	"errors"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Bitbucket Server repository, built from the
// instance url, the project key ("owner") and the repository.
//
// Bitbucket Server clones over https from "/scm/<project>/<repository>.git" and over
// ssh from "/<project>/<repository>.git", so a gittag resource reading a clone url
// may report a different identity. Set "purl" in the manifest to make them match.
func (s *Stash) Purl() (string, error) {
	baseURL := strings.TrimSpace(s.spec.URL)
	if baseURL == "" {
		return "", errors.New("missing Bitbucket Server url")
	}

	if !strings.Contains(baseURL, "://") {
		baseURL = "https://" + baseURL
	}

	return purl.FromRepo(baseURL, "", s.spec.Owner, s.spec.Repository)
}
