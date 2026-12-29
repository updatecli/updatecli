package oci

import (
	"errors"
	"net/url"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of an OCI artifact, without version: "pkg:oci/<name>"
// with a "repository_url" qualifier holding the artifact repository, its name included.
// The tag or digest of the reference, if any, is ignored. An artifact on a local registry,
// such as localhost:5000, gives no purl.
// https://github.com/package-url/purl-spec/blob/main/types-doc/oci-definition.md
func Purl(reference string) (string, error) {
	ref, err := name.ParseReference(strings.TrimSpace(reference), name.WeakValidation)
	if err != nil {
		// Neither the reference nor the parser error, which quotes it, is shown: a
		// reference with credentials would reach the logs and the report.
		return "", errors.New("parsing the artifact reference")
	}

	repository := ref.Context()
	registry := repository.RegistryStr()

	// An artifact of a registry on the machine running Updatecli identifies no package
	// shared with anyone else.
	if u, err := url.Parse("https://" + registry); err != nil || !purl.RemoteHost(u.Hostname()) {
		return "", nil
	}

	path := repository.RepositoryStr()
	artifactName := path[strings.LastIndex(path, "/")+1:]

	return purl.Build(packageurl.TypeOCI, "", artifactName, map[string]string{
		purl.QualifierRepositoryURL: registry + "/" + path,
	})
}
