package pypi

import (
	"errors"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the PyPI package, such as pkg:pypi/django-rest-framework.
// An index other than pypi.org is set as the "repository_url" qualifier.
func (p *Pypi) Purl() (string, error) {
	if p.spec.Name == "" {
		return "", errors.New("missing pypi package name")
	}

	repositoryURL, err := purl.RepositoryURL(p.spec.URL, purl.DefaultRepositories(packageurl.TypePyPi)...)
	if err != nil {
		return "", err
	}

	return purl.Build(packageurl.TypePyPi, "", p.spec.Name, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}
