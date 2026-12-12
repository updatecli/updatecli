package eksaddon

import (
	"context"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source returns the EKS add-on version matching the spec
func (e *EKSAddon) Source(ctx context.Context, pathResolver pathresolver.Resolver, resultSource *result.Source) error {
	versions, err := e.versions(ctx)
	if err != nil {
		return err
	}

	found, err := e.versionFilter.Search(versions)
	if err != nil || found.GetVersion() == "" {
		return fmt.Errorf("no version of EKS add-on %q found in region %s matching %s %q: %v",
			e.Spec.Addon, e.Spec.Region, e.versionFilter.Kind, e.versionFilter.Pattern, err)
	}

	resultSource.Result = result.SUCCESS
	resultSource.Information = found.GetVersion()
	resultSource.Description = fmt.Sprintf("EKS add-on %s version %s found", e.Spec.Addon, found.GetVersion())

	return nil
}
