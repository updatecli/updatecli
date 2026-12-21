package jenkins

import (
	packageurl "github.com/package-url/packageurl-go"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of Jenkins core, the Maven artifact the versions are
// read from, on the Jenkins repository rather than Maven Central. A maven resource
// reading jenkins-war from that repository reports the same identity. The release
// line, stable or weekly, does not change the identity.
func (j *Jenkins) Purl() (string, error) {
	repositoryURL, err := purl.RepositoryURL(jenkinsRepositoryURL)
	if err != nil {
		return "", err
	}

	return purl.Build(packageurl.TypeMaven, "org.jenkins-ci.main", "jenkins-war", map[string]string{
		purl.QualifierRepositoryURL: repositoryURL,
	})
}
