package cargopackage

import (
	"context"
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source returns the latest npm package version
func (cp CargoPackage) Source(ctx context.Context, pathResolver pathresolver.Resolver, resultSource *result.Source) error {
	log.Debugf("Registry RootDir: %s, base directory: %s", cp.registry.RootDir, pathResolver.Dir())
	switch cp.isSCM {
	case true:
		// With an scm, the registry data is in the checkout.
		cp.registry.RootDir = pathResolver.Dir()
	case false:
		if cp.registry.RootDir != "" {
			// An empty RootDir means "no local registry checkout", so it must not be
			// resolved to the base directory.
			cp.registry.RootDir = pathResolver.Join(cp.registry.RootDir)
		}
	}

	version, _, err := cp.getVersions(ctx)
	if err != nil {
		/*
			Every version is still cooling down, or the registry can't date them, which is an
			expected state of the age filter rather than a failure, so the source is skipped instead.
		*/
		if errors.Is(err, age.ErrNoVersionMatchingAge) {
			log.Debugln(err)
			resultSource.Result = result.SKIPPED
			resultSource.Description = fmt.Sprintf("no version of the cargo package %q matches the age filter yet", cp.spec.Package)
			// Without release dates, the age filter can't be applied, however long it waits
			if errors.Is(err, errNoReleaseDate) {
				resultSource.Description = fmt.Sprintf("the registry reports no release date for the versions of the cargo package %q matching the version filter, so the age filter can't be applied", cp.spec.Package)
			}
			return nil
		}

		return fmt.Errorf("get cargo packages versions: %w", err)
	}

	if version == "" {
		return fmt.Errorf("no version found for cargo package name %q", cp.spec.Package)
	}

	resultSource.Result = result.SUCCESS
	resultSource.Information = version
	resultSource.Description = fmt.Sprintf("version %q found for cargo package name %q", version, cp.spec.Package)
	return nil
}
