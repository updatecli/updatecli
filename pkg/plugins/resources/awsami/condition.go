package awsami

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Condition tests if an image matching the specific filters exists.
func (a *AMI) Condition(_ context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver) (pass bool, message string, err error) {
	if scm != nil {
		log.Warningf("condition with SCM is not supported, please remove the scm block")
		return false, "", errors.New("condition with SCM is not supported")
	}

	// It's an error if the upstream source is empty and the user does not provide any filter
	// then it mean
	if source == "" && len(a.Spec.Filters) == 0 {
		return false, "", ErrNoFilter
	}

	isFilterDefined := func(filter string) (found bool) {
		for i := 0; i < len(a.Spec.Filters); i++ {
			if strings.Compare(a.Spec.Filters[i].Name, filter) == 0 {
				found = true
				break
			}
		}
		return found
	}

	// Set image-id to source output if not yet defined
	if !isFilterDefined("image-id") && len(source) > 0 {
		a.Spec.Filters = append(a.Spec.Filters, Filter{
			Name:   "image-id",
			Values: source,
		})
	}

	log.Debugf("Looking for latest AMI ID matching:\n  ---\n  %s\n  ---\n\n",
		strings.TrimRight(
			strings.ReplaceAll(a.Spec.String(), "\n", "\n  "), "\n "))

	foundAMI, err := a.getLatestAmiID()
	if err != nil {
		return false, "", fmt.Errorf("getting latest AMI ID: %w", err)
	}

	if len(foundAMI) > 0 {
		return true, fmt.Sprintf("AMI %q found\n", foundAMI), nil
	}

	return false, fmt.Sprintf("no AMI found matching criteria for region %s\n", a.queriedRegion()), nil
}
