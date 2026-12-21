package cargopackage

import (
	"errors"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Cargo package, such as pkg:cargo/serde.
// A registry other than crates.io is set as the "repository_url" qualifier. A registry
// only known by its local directory gives no purl, as that directory does not identify it.
// A registry index read through an scm gives no purl here: PurlFromSCM builds it from
// the scm url.
func (cp *CargoPackage) Purl() (string, error) {
	if cp.spec.Package == "" {
		return "", errors.New("missing cargo package name")
	}

	if cp.isSCM {
		return "", nil
	}

	if cp.spec.Registry.URL == "" && cp.spec.Registry.RootDir != "" {
		return "", errors.New("a cargo registry only known by its local directory has no package url")
	}

	repositoryURL, err := purl.RepositoryURL(cp.spec.Registry.URL, purl.DefaultRepositories(packageurl.TypeCargo)...)
	if err != nil {
		return "", err
	}

	return purl.Build(packageurl.TypeCargo, "", cp.spec.Package, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}

// PurlFromSCM returns the package URL of the Cargo package read from the registry
// index cloned from scmURL, which is set as the "repository_url" qualifier unless it
// is the crates.io index. An scm url that is not a url, such as an scp-like ssh url,
// gives an error rather than the crates.io identity.
func (cp *CargoPackage) PurlFromSCM(scmURL string) (string, error) {
	if !cp.isSCM {
		return "", nil
	}

	if cp.spec.Package == "" {
		return "", errors.New("missing cargo package name")
	}

	if strings.TrimSpace(scmURL) == "" {
		return "", errors.New("missing the url of the cargo registry index scm")
	}

	// Git reads a url without scheme and without ":" as a local path, such as
	// "alice.work/crates-index.git", which the registry host reading of RepositoryURL
	// would publish as a remote registry: such an scm url gives no purl.
	if !strings.Contains(scmURL, "://") {
		return "", errors.New("the url of the cargo registry index scm gives no package url")
	}

	// The error never quotes the url: one redact.URL cannot parse, such as
	// "user:token@host:path", would be logged with its credentials.
	repositoryURL, err := purl.RepositoryURL(scmURL, purl.DefaultRepositories(packageurl.TypeCargo)...)
	if err != nil {
		return "", errors.New("the url of the cargo registry index scm gives no package url")
	}

	return purl.Build(packageurl.TypeCargo, "", cp.spec.Package, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}
