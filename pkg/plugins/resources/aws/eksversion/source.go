package eksversion

import (
	"context"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source returns the EKS Kubernetes version matching the spec
func (e *EKSVersion) Source(ctx context.Context, pathResolver pathresolver.Resolver, resultSource *result.Source) error {
	versions, err := e.versions(ctx)
	if err != nil {
		return err
	}

	found, err := e.versionFilter.Search(versions)
	if err != nil || found.GetVersion() == "" {
		return fmt.Errorf("no EKS version found in region %s matching %s %q: %v",
			e.Spec.Region, e.versionFilter.Kind, e.versionFilter.Pattern, err)
	}

	resultSource.Result = result.SUCCESS
	resultSource.Information = found.GetVersion()
	resultSource.Description = fmt.Sprintf("EKS version %s found", found.GetVersion())

	return nil
}
