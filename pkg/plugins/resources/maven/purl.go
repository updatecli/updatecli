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
//   - a single other repository, listed before any Maven Central entry, is set as the qualifier
//   - several other repositories, or one listed after Maven Central, give no purl, as the
//     repository serving the artifact is unknown.
func (m *Maven) Purl() (string, error) {
	if m.spec.GroupID == "" || m.spec.ArtifactID == "" {
		return "", errors.New("missing maven groupid or artifactid")
	}

	central := purl.DefaultRepositories(packageurl.TypeMaven)
	repositoryURL, err := purl.RepositoryURL(m.spec.Repository, central...)
	if err != nil {
		return "", err
	}

	if repositoryURL == "" && len(m.spec.Repositories) > 0 {
		centralListed := false
		for _, repository := range m.spec.Repositories {
			u, err := purl.RepositoryURL(repository, central...)
			if err != nil {
				return "", err
			}
			switch {
			case u == "":
				centralListed = true
			case centralListed, repositoryURL != "" && repositoryURL != u:
				return "", nil
			default:
				repositoryURL = u
			}
		}
	}

	return purl.Build(packageurl.TypeMaven, m.spec.GroupID, m.spec.ArtifactID, map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}
