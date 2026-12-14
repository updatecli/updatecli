package eksversion

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Condition checks that an EKS Kubernetes version is available with the spec status and default flag
func (e *EKSVersion) Condition(ctx context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver) (pass bool, message string, err error) {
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

	versions, err := e.versions(ctx)
	if err != nil {
		return false, "", err
	}

	if slices.Contains(versions, versionToCheck) {
		return true, fmt.Sprintf("EKS version %s available in region %s", versionToCheck, e.Spec.Region), nil
	}

	return false, fmt.Sprintf("EKS version %s not available in region %s", versionToCheck, e.Spec.Region), nil
}
