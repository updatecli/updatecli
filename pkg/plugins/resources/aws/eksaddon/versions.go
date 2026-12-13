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
	// errAddonNotListed means EKS returned no entry for the add-on: either the
	// add-on doesn't exist, or it has no version for the spec Kubernetes version.
	errAddonNotListed = errors.New("EKS add-on not listed")
)

// versions returns the add-on versions matching the spec Kubernetes version and
// default flag, oldest first.
func (e *EKSAddon) versions(ctx context.Context) ([]string, error) {
	apiClient, err := e.eksClient(ctx)
	if err != nil {
		return nil, err
	}

	input := &eks.DescribeAddonVersionsInput{
		AddonName: aws.String(e.Spec.Addon),
	}
	if e.Spec.KubernetesVersion != "" {
		input.KubernetesVersion = aws.String(e.Spec.KubernetesVersion)
	}

	found := false
	var versions []string
	paginator := eks.NewDescribeAddonVersionsPaginator(apiClient, input, func(o *eks.DescribeAddonVersionsPaginatorOptions) {
		// Stop rather than loop forever if the endpoint keeps returning the same token.
		o.StopOnDuplicateToken = true
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describing versions of EKS add-on %q in region %s: %w", e.Spec.Addon, e.Spec.Region, err)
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

	if !found {
		if e.Spec.KubernetesVersion != "" {
			return nil, fmt.Errorf("%w: EKS add-on %q not found for Kubernetes version %s in region %s",
				errAddonNotListed, e.Spec.Addon, e.Spec.KubernetesVersion, e.Spec.Region)
		}
		return nil, fmt.Errorf("%w: EKS add-on %q not found in region %s", errAddonNotListed, e.Spec.Addon, e.Spec.Region)
	}

	// The API lists newest first, but version.Filter expects oldest first.
	slices.SortStableFunc(versions, compareVersions)

	return versions, nil
}

// isDefault reports whether EKS installs v by default for the spec Kubernetes version.
func (e *EKSAddon) isDefault(v types.AddonVersionInfo) bool {
	return slices.ContainsFunc(v.Compatibilities, func(c types.Compatibility) bool {
		return c.DefaultVersion && aws.ToString(c.ClusterVersion) == e.Spec.KubernetesVersion
	})
}

func compareVersions(a, b string) int {
	va, errA := sv.NewVersion(a)
	vb, errB := sv.NewVersion(b)
	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}
	return va.Compare(vb)
}
