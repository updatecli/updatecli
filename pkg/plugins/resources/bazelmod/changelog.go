package bazelmod

import (
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/resources/bazelregistry"
)

// newRegistry returns the resource reading a module from a Bazel registry. It is
// a variable so the tests can use their own registry.
var newRegistry = bazelregistry.New

// Changelog returns the release notes after "from" up to "to", as the
// bazelregistry resource finds them. A bazel_dep entry doesn't name the registry
// of the module, so the Bazel Central Registry is assumed, as Purl does.
func (b *Bazelmod) Changelog(from, to string) *result.Changelogs {
	// An entry without version relies on an override, which may take the module
	// from somewhere else than a registry.
	if to == "" {
		return nil
	}

	registry, err := newRegistry(bazelregistry.Spec{Module: b.spec.Module})
	if err != nil {
		log.Debugf("failed to init bazel registry: %s", err)
		return nil
	}

	return registry.Changelog(from, to)
}
