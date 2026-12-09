package eksversion

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
)

// versions returns the EKS Kubernetes versions matching the spec status and default flag.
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
	paginator := eks.NewDescribeClusterVersionsPaginator(apiClient, input)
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

	return versions, nil
}
