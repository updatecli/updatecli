package eksaddon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Condition checks that an EKS add-on version is available for the spec Kubernetes version and default flag
func (e *EKSAddon) Condition(ctx context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver) (pass bool, message string, err error) {
	if scm != nil {
		log.Debugln("scm is not supported, ignoring")
	}

	versionToCheck := cmp.Or(e.Spec.Version, source)
	if versionToCheck == "" {
		return false, "", errors.New("no version to check: set \"version\" or use a source")
	}

	versions, err := e.versions(ctx)
	if err != nil {
		// EKS lists nothing for a Kubernetes version it doesn't support yet, so
		// the add-on version isn't available rather than the check being broken.
		if errors.Is(err, errAddonNotListed) && e.Spec.KubernetesVersion != "" {
			return false, fmt.Sprintf("EKS add-on %s has no version for Kubernetes %s in region %s",
				e.Spec.Addon, e.Spec.KubernetesVersion, e.Spec.Region), nil
		}
		return false, "", err
	}

	if slices.Contains(versions, versionToCheck) {
		return true, fmt.Sprintf("EKS add-on %s version %s available in region %s", e.Spec.Addon, versionToCheck, e.Spec.Region), nil
	}

	return false, fmt.Sprintf("EKS add-on %s version %s not available in region %s", e.Spec.Addon, versionToCheck, e.Spec.Region), nil
}
