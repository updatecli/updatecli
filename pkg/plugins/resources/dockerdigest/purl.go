package dockerdigest

import "github.com/updatecli/updatecli/pkg/plugins/utils/docker"

// Purl returns the package URL of the image, without version: the digest is the
// source value, not part of the identity.
func (d *DockerDigest) Purl() (string, error) {
	return docker.Purl(d.spec.Image)
}
