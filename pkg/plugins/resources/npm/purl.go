package npm

import (
	"errors"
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

	repositoryURL, err := purl.RepositoryURL(n.registryURLFor(n.spec.Name), purl.DefaultRepositories(packageurl.TypeNPM)...)
	if err != nil {
		return "", err
	}

	return purl.Build(packageurl.TypeNPM, namespace, name, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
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
