package bazelmod

import (
	"errors"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Bazel module read from the MODULE.bazel file,
// the same as the bazelregistry kind gives for the Bazel Central Registry.
// The purl specification has no bazel type yet, hence a type named after it.
func (b *Bazelmod) Purl() (string, error) {
	if b.spec.Module == "" {
		return "", errors.New("missing bazel module")
	}

	return purl.Build("bazel", "", b.spec.Module, nil)
}
