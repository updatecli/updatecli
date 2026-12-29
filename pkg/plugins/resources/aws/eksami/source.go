package eksami

import (
	"context"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source returns the requested attribute of the recommended EKS optimized AMI
func (e *EKSAMI) Source(ctx context.Context, pathResolver pathresolver.Resolver, resultSource *result.Source) error {
	recommended, err := e.recommended(ctx)
	if err != nil {
		return err
	}

	value := recommended.get(e.Spec.Output)
	if value == "" {
		return fmt.Errorf("recommended EKS optimized AMI for %s has no %s", e.description(), e.Spec.Output)
	}

	resultSource.Result = result.SUCCESS
	resultSource.Information = value
	resultSource.Description = fmt.Sprintf("recommended EKS optimized AMI %s %s found for %s", e.Spec.Output, value, e.description())

	return nil
}
