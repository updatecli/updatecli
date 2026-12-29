package dockerimage

import "github.com/updatecli/updatecli/pkg/plugins/utils/docker"

// Purl returns the package URL of the image, without version.
func (di *DockerImage) Purl() (string, error) {
	return docker.Purl(di.spec.Image)
}
