package maven

import (
	"errors"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Maven artifact, such as
// pkg:maven/org.jenkins-ci.main/jenkins-war.
//
// The "repository_url" qualifier is set to the repository serving the artifact when it
// is not Maven Central. With "repositories", the repositories are queried in order and
// the first one returning a version wins, with Maven Central last when not listed, so:
//   - repositories naming only Maven Central give the Maven Central identity
//   - any other repository gives no purl: Maven Central is always queried too, so the
//     repository serving the artifact is unknown before the lookup.
//
// A repository url with a query, a fragment or an escaped "/" gives no purl, as they
// may select another feed at the same path (see purl.RoutesBeyondPath).
func (m *Maven) Purl() (string, error) {
	if m.spec.GroupID == "" || m.spec.ArtifactID == "" {
		return "", errors.New("missing maven groupid or artifactid")
	}

	if purl.RoutesBeyondPath(m.spec.Repository) {
		return "", nil
	}

	central := purl.DefaultRepositories(packageurl.TypeMaven)
	repositoryURL, err := purl.RepositoryURL(m.spec.Repository, central...)
	if err != nil {
		return "", err
	}

	// "repository" set, even to Maven Central, takes precedence over "repositories".
	if m.spec.Repository == "" {
		for _, repository := range m.spec.Repositories {
			if purl.RoutesBeyondPath(repository) {
				return "", nil
			}
			u, err := purl.RepositoryURL(repository, central...)
			if err != nil {
				return "", err
			}
			if u != "" {
				return "", nil
			}
		}
	}

	return purl.Build(packageurl.TypeMaven, m.spec.GroupID, m.spec.ArtifactID, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}
