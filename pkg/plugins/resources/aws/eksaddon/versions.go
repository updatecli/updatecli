package eksaddon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	sv "github.com/Masterminds/semver/v3"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
)

var (
	// errAddonNotFound means the add-on doesn't exist in the region.
	errAddonNotFound = errors.New("EKS add-on not found")
	// errNoKubernetesVersion means the add-on exists but EKS lists no version of
	// it for the spec Kubernetes version, for example one EKS doesn't support yet.
	errNoKubernetesVersion = errors.New("no EKS add-on version for the Kubernetes version")
)

// versions returns the add-on versions matching the spec Kubernetes version and
// default flag, oldest first.
func (e *EKSAddon) versions(ctx context.Context) ([]string, error) {
	versions, found, err := e.listVersions(ctx, e.Spec.KubernetesVersion)
	if err != nil {
		return nil, err
	}

	if !found && e.Spec.KubernetesVersion != "" {
		// EKS lists nothing both for an unknown add-on and for a Kubernetes
		// version it has no add-on version for, so ask again without the
		// Kubernetes version to tell them apart.
		_, found, err = e.listVersions(ctx, "")
		if err != nil {
			return nil, err
		}
		if found {
			return nil, fmt.Errorf("%w: EKS add-on %q has no version for Kubernetes %s in region %s",
				errNoKubernetesVersion, e.Spec.Addon, e.Spec.KubernetesVersion, e.Spec.Region)
		}
	}

	if !found {
		return nil, fmt.Errorf("%w: EKS add-on %q not found in region %s", errAddonNotFound, e.Spec.Addon, e.Spec.Region)
	}

	// The API lists newest first, but version.Filter expects oldest first.
	slices.SortStableFunc(versions, compareVersions)

	return versions, nil
}

// listVersions returns the add-on versions EKS lists for kubernetesVersion, or for
// any Kubernetes version when empty, and whether EKS listed the add-on at all.
func (e *EKSAddon) listVersions(ctx context.Context, kubernetesVersion string) (versions []string, found bool, err error) {
	apiClient, err := e.eksClient(ctx)
	if err != nil {
		return nil, false, err
	}

	input := &eks.DescribeAddonVersionsInput{
		AddonName: aws.String(e.Spec.Addon),
	}
	if kubernetesVersion != "" {
		input.KubernetesVersion = aws.String(kubernetesVersion)
	}

	paginator := eks.NewDescribeAddonVersionsPaginator(apiClient, input, func(o *eks.DescribeAddonVersionsPaginatorOptions) {
		// Stop rather than loop forever if the endpoint keeps returning the same token.
		o.StopOnDuplicateToken = true
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("describing versions of EKS add-on %q in region %s: %w", e.Spec.Addon, e.Spec.Region, err)
		}
		for _, addon := range page.Addons {
			if aws.ToString(addon.AddonName) != e.Spec.Addon {
				continue
			}
			found = true
			for _, v := range addon.AddonVersions {
				if v.AddonVersion != nil && (!e.Spec.DefaultOnly || e.isDefault(v)) {
					versions = append(versions, *v.AddonVersion)
				}
			}
		}
	}

	return versions, found, nil
}

// isDefault reports whether EKS installs v by default for the spec Kubernetes version.
func (e *EKSAddon) isDefault(v types.AddonVersionInfo) bool {
	return slices.ContainsFunc(v.Compatibilities, func(c types.Compatibility) bool {
		return c.DefaultVersion && aws.ToString(c.ClusterVersion) == e.Spec.KubernetesVersion
	})
}

// compareVersions orders semver versions by precedence, after any version that
// isn't semver, so the latest semver version always sorts last. Versions that
// aren't semver compare as strings among themselves, keeping the order total.
func compareVersions(a, b string) int {
	va, errA := sv.NewVersion(a)
	vb, errB := sv.NewVersion(b)
	switch {
	case errA != nil && errB != nil:
		return strings.Compare(a, b)
	case errA != nil:
		return -1
	case errB != nil:
		return 1
	}
	return va.Compare(vb)
}
