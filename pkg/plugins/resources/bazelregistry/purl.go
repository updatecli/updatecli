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
// qualifier, as its root url, without the module metadata path.
func (b *Bazelregistry) Purl() (string, error) {
	if b.spec.Module == "" {
		return "", errors.New("missing bazel module")
	}

	// The suffix is removed from the parsed path, so a query or a fragment after it
	// does not keep it in the registry url. An unparsable url is left to RepositoryURL,
	// which refuses it.
	registry := b.spec.URL
	if u, err := url.Parse(registry); err == nil {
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
