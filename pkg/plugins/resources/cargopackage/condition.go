package cargopackage

import (
	"context"
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Condition checks if a cargo package with a specific version is published
// We assume that if we can't find the package version in the index, then it means it doesn't exist.
func (cp *CargoPackage) Condition(ctx context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver) (pass bool, message string, err error) {
	if scm != nil {
		path := scm.GetDirectory()
		if cp.spec.Registry.RootDir != "" {
			log.Warningf("Registry.RootDir is defined and set to %q but is overridden by the scm definition %q",
				cp.spec.Registry.RootDir,
				path)
		}
		if cp.spec.Registry.URL != "" {
			log.Warningf("Registry.URL is defined and set to %q but is overridden by the scm definition %q",
				cp.spec.Registry.URL,
				path)
		}
		cp.registry.RootDir = path
	} else if cp.registry.RootDir != "" {
		// An empty RootDir means "no local registry checkout", so it must not be
		// resolved to the base directory.
		cp.registry.RootDir = pathResolver.Join(cp.registry.RootDir)
	}

	versionToCheck := cp.spec.Version
	if versionToCheck == "" {
		versionToCheck = source
	}
	if len(versionToCheck) == 0 {
		return false, "", errors.New("no version defined")
	}

	_, versions, err := cp.getVersions(ctx)
	/*
		A cooldown still running means no version is usable yet, which the loop below
		already reports as an unmet condition, so it isn't surfaced as an error.
	*/
	if err != nil && !errors.Is(err, age.ErrNoVersionMatchingAge) {
		return false, "", fmt.Errorf("getting cargo package version: %w", err)
	}

	for _, v := range versions {
		if v == versionToCheck {
			return true, fmt.Sprintf("release version %q available\n", versionToCheck), nil
		}
	}

	return false, fmt.Sprintf("version %q doesn't exist\n", versionToCheck), nil
}
