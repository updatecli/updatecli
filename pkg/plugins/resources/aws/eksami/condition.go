package eksami

import (
	"context"
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Condition checks that an EKS optimized AMI release is still published
func (e *EKSAMI) Condition(ctx context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver) (pass bool, message string, err error) {
	if scm != nil {
		log.Debugln("scm is not supported, ignoring")
	}

	versionToCheck := e.Spec.Version
	if versionToCheck == "" {
		versionToCheck = source
	}
	if versionToCheck == "" {
		return false, "", errors.New("no version to check: set \"version\" or use a source")
	}

	images, err := e.images(ctx)
	if err != nil {
		return false, "", err
	}

	for _, img := range images {
		if img.get(e.Spec.Output) == versionToCheck {
			return true, fmt.Sprintf("EKS optimized AMI %s %s published for %s", e.Spec.Output, versionToCheck, e.description()), nil
		}
	}

	return false, fmt.Sprintf("EKS optimized AMI %s %s not published for %s", e.Spec.Output, versionToCheck, e.description()), nil
}
