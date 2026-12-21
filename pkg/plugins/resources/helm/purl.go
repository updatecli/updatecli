package helm

import (
	"errors"
	"net/url"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

const (
	ociScheme = "oci://"
)

// Purl returns the package URL of the chart, without version.
// A chart served from an OCI registry is an OCI artifact, so it gets the "oci" type,
// and its "repository_url" is the repository of the chart, registry path and chart
// name, without scheme, such as ghcr.io/org/charts/mychart.
// A chart served from a chart repository gets the "helm" type, and its
// "repository_url" is the repository url.
// Credentials of the url are left out, as purls are published in reports. A chart
// repository url with a query, a fragment or an escaped "/" gives no purl, as they may
// select another feed at the same path (see purl.RoutesBeyondPath); an OCI url only
// loses its query. A chart read from a local repository,
// "file://", a path or no url at all, gives no purl either.
func (c *Chart) Purl() (string, error) {
	if c.spec.Name == "" {
		return "", errors.New("missing chart name")
	}

	// A local chart repository, a "file://" url, a path without scheme or no url,
	// which reads the index of the working directory, identifies no package, and its
	// path would publish the layout of the machine running Updatecli. The test
	// matches the one Source uses to pick a remote reader.
	if !strings.HasPrefix(c.spec.URL, "https://") && !strings.HasPrefix(c.spec.URL, "http://") && !strings.HasPrefix(c.spec.URL, ociScheme) {
		return "", nil
	}

	// The index of a chart repository is fetched with the query of its url, which may
	// select a feed. An OCI reference is not routed by it.
	if !strings.HasPrefix(c.spec.URL, ociScheme) && purl.RoutesBeyondPath(c.spec.URL) {
		return "", nil
	}

	// A chart repository url may name its index, which Source appends otherwise, so
	// both spellings give one identity.
	registry := c.spec.URL
	if !strings.HasPrefix(registry, ociScheme) {
		if u, err := url.Parse(registry); err == nil {
			// Only a path ending with the index names it: "index.yaml/" is a directory.
			u.Path = strings.TrimSuffix(u.Path, "/index.yaml")
			u.RawPath = ""
			registry = u.String()
		}
	}

	repositoryURL, err := purl.RepositoryURL(registry)
	if err != nil {
		return "", err
	}
	purlType := packageurl.TypeHelm

	if strings.HasPrefix(repositoryURL, ociScheme) {
		// The oci "repository_url" is the repository of the artifact, its name included.
		repositoryURL = strings.TrimPrefix(repositoryURL, ociScheme) + "/" + c.spec.Name
		purlType = packageurl.TypeOCI
	}

	return purl.Build(purlType, "", c.spec.Name, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}
