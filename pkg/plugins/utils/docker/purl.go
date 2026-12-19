package docker

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of a container image, without version.
// The tag or digest of the image reference, if any, is ignored.
// Images on Docker Hub, however spelled, get no qualifier, and the official ones the
// "library" namespace. Images on any other remote registry get a "repository_url"
// qualifier holding the registry host. Images on a local registry, such as
// localhost:5000, give no purl.
//
// The image is the one written in the manifest, not the one a registry mapping
// resolves it to: a mirror serves the same package.
func Purl(image string) (string, error) {
	ref, err := name.ParseReference(strings.TrimSpace(image), name.WeakValidation)
	if err != nil {
		// Neither the image nor the parser error, which quotes it, is shown: a
		// reference with credentials, such as "user:secret@registry/app", would
		// reach the logs and the report.
		return "", errors.New("parsing the image reference")
	}

	repository := ref.Context()

	qualifiers := map[string]string{}
	// Registry hosts are case insensitive, so every spelling gives one identity.
	if registry := strings.ToLower(repository.RegistryStr()); !slices.Contains(purl.DefaultRepositories(packageurl.TypeDocker), registry) {
		// An image of a registry on the machine running Updatecli, such as
		// localhost:5000, identifies no package shared with anyone else.
		if u, err := url.Parse("https://" + registry); err != nil || !purl.RemoteHost(u.Hostname()) {
			return "", nil
		}
		qualifiers[purl.QualifierRepositoryURL] = registry
	}

	// RepositoryStr already prefixes Docker Hub official images with "library/".
	path := repository.RepositoryStr()
	namespace, imageName := "", path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		namespace, imageName = path[:i], path[i+1:]
	}

	return purl.Build(packageurl.TypeDocker, namespace, imageName, qualifiers)
}
