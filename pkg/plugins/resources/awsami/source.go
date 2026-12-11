package awsami

import (
	"context"
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source returns the latest AMI matching filter(s)
func (a *AMI) Source(_ context.Context, pathResolver pathresolver.Resolver, resultSource *result.Source) error {
	log.Debugf("Looking for latest AMI ID matching:\n  ---\n  %s\n  ---\n\n",
		strings.TrimRight(
			strings.ReplaceAll(a.Spec.String(), "\n", "\n  "), "\n "))

	// It's an error if the upstream source is empty and the user does not provide any filter
	// then it mean
	if len(a.Spec.Filters) == 0 {
		return ErrNoFilter
	}

	foundAMI, err := a.getLatestAmiID()

	if err != nil {
		return fmt.Errorf("get latest AMI id: %w", err)
	}

	if len(foundAMI) > 0 {

		resultSource.Result = result.SUCCESS
		resultSource.Information = foundAMI
		resultSource.Description = fmt.Sprintf("AMI %q found\n", foundAMI)
		return nil
	}

	resultSource.Result = result.FAILURE
	resultSource.Description = fmt.Sprintf("no AMI found matching criteria in region %s\n", a.queriedRegion())

	return nil
}
