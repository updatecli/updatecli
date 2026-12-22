package dockerimage

import (
	"github.com/updatecli/updatecli/pkg/core/result"
)

// Changelog returns the changelog for this resource, or nil if not supported
func (di *DockerImage) Changelog(from, to string) *result.Changelogs {
	return nil
}
