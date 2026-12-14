package eksversion

import (
	"context"
	"fmt"
	"slices"
	"strings"

	sv "github.com/Masterminds/semver/v3"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
)

// versions returns the EKS Kubernetes versions matching the spec status and
// default flag, oldest first.
func (e *EKSVersion) versions(ctx context.Context) ([]string, error) {
	apiClient, err := e.eksClient(ctx)
	if err != nil {
		return nil, err
	}

	input := &eks.DescribeClusterVersionsInput{
		VersionStatus: e.Spec.versionStatus(),
	}
	if e.Spec.DefaultOnly {
		input.DefaultOnly = aws.Bool(true)
	}

	var versions []string
	paginator := eks.NewDescribeClusterVersionsPaginator(apiClient, input, func(o *eks.DescribeClusterVersionsPaginatorOptions) {
		// Stop rather than loop forever if the endpoint keeps returning the same token.
		o.StopOnDuplicateToken = true
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describing EKS cluster versions in region %s: %w", e.Spec.Region, err)
		}
		for _, v := range page.ClusterVersions {
			if v.ClusterVersion != nil {
				versions = append(versions, *v.ClusterVersion)
			}
		}
	}

	// The API lists newest first, but version.Filter expects oldest first.
	slices.SortStableFunc(versions, compareVersions)

	return versions, nil
}

func compareVersions(a, b string) int {
	va, errA := sv.NewVersion(a)
	vb, errB := sv.NewVersion(b)
	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}
	return va.Compare(vb)
}
