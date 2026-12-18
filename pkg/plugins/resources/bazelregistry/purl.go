package bazelregistry

import (
	"errors"
	"net/url"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

const (
	// moduleMetadataSuffix ends the registry url templates, after the registry root.
	moduleMetadataSuffix = "/modules/{module}/metadata.json"
)

// Purl returns the package URL of the Bazel module, such as pkg:bazel/rules_go.
// The purl specification has no bazel type yet, hence a type named after it.
// A registry other than the Bazel Central Registry is set as the "repository_url"
// qualifier, as its root url, without the module metadata path. A url with a query
// or a fragment gives no purl: they may select another feed or revision of the same
// registry path, which the purl, leaving them out, could not tell apart.
func (b *Bazelregistry) Purl() (string, error) {
	if b.spec.Module == "" {
		return "", errors.New("missing bazel module")
	}

	// An unparsable url is left to RepositoryURL, which refuses it.
	registry := b.spec.URL
	if u, err := url.Parse(registry); err == nil {
		if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return "", nil
		}
		u.Path = strings.TrimSuffix(u.Path, moduleMetadataSuffix)
		u.RawPath = ""
		registry = u.String()
	}

	repositoryURL, err := purl.RepositoryURL(registry, purl.DefaultRepositories("bazel")...)
	if err != nil {
		return "", err
	}

	return purl.Build("bazel", "", b.spec.Module, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}
