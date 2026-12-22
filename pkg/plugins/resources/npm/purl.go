package npm

import (
	"errors"
	"net/url"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the npm package, such as pkg:npm/%40updatecli/website.
// A registry other than the public one is set as the "repository_url" qualifier.
// A scoped package whose scope registry the npmrc configuration sets but Updatecli does
// not read, such as one served over http, gives no purl rather than the public identity.
func (n *Npm) Purl() (string, error) {
	name := strings.Trim(n.spec.Name, "/")
	if name == "" {
		return "", errors.New("missing npm package name")
	}

	namespace := ""
	if strings.HasPrefix(name, "@") {
		if i := strings.Index(name, "/"); i > 0 {
			namespace, name = name[:i], name[i+1:]
		}
	}

	if namespace != "" && n.rcConfig.IgnoredScopes[namespace] {
		return "", nil
	}

	registry := n.registryURLFor(n.spec.Name)
	if registry != n.rcConfig.Registries["default"].Url && hasPath(registry) {
		return "", nil
	}

	repositoryURL, err := purl.RepositoryURL(registry, purl.DefaultRepositories(packageurl.TypeNPM)...)
	if err != nil {
		return "", err
	}

	return purl.Build(packageurl.TypeNPM, namespace, name, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}

// MayBePrivate returns true when the package is read with a token, from "registrytoken" or
// the npmrc configuration. The public registry serves private packages to the accounts
// allowed to read them, so its default identity, without "repository_url", tells nothing
// of the package visibility: its name must not reach a third party, such as osv.dev.
func (n *Npm) MayBePrivate() bool {
	return n.registryFor(n.spec.Name).AuthToken != ""
}

// hasPath reports whether a registry url has a path, which may carry a token, as
// with Cloudsmith or Gemfury registries. A scope registry read from the npmrc file
// is not in the report configuration, so unlike "url" its path must not be
// published through the purl: such a package gives no purl.
func hasPath(registry string) bool {
	u, err := url.Parse(registry)
	return err != nil || strings.Trim(u.EscapedPath(), "/") != ""
}

// registryURLFor returns the url of the registry serving a package. A scope the
// npmrc configuration maps to a registry without an "_authToken" line has no entry
// in Registries, so its url is taken from the scope itself, rather than reporting
// the package as one of the public registry.
func (n *Npm) registryURLFor(packageName string) string {
	if u := n.registryFor(packageName).Url; u != "" {
		return u
	}

	if i := strings.Index(packageName, "/"); strings.HasPrefix(packageName, "@") && i > 0 {
		if scope, ok := n.rcConfig.Scopes[packageName[:i]]; ok && scope != "" {
			return "https://" + scope
		}
	}

	return ""
}
