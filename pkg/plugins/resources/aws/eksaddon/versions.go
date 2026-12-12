package eksaddon

import (
	"context"
	"fmt"
	"slices"
	"strings"

	sv "github.com/Masterminds/semver/v3"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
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
	paginator := eks.NewDescribeAddonVersionsPaginator(apiClient, input)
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
		return nil, fmt.Errorf("EKS add-on %q not found in region %s", e.Spec.Addon, e.Spec.Region)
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
