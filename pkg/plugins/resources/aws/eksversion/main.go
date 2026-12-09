package eksversion

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// EKSClientAPI defines the EKS operations used by this resource.
type EKSClientAPI interface {
	DescribeClusterVersions(ctx context.Context, params *eks.DescribeClusterVersionsInput, optFns ...func(*eks.Options)) (*eks.DescribeClusterVersionsOutput, error)
}

// EKSVersion retrieves Amazon EKS Kubernetes versions.
type EKSVersion struct {
	Spec          Spec
	versionFilter version.Filter
	versionStatus types.VersionStatus
	apiClient     EKSClientAPI
}

// New returns a reference to a newly initialized EKSVersion object from a Spec.
func New(spec interface{}) (*EKSVersion, error) {
	newSpec := Spec{}
	if err := mapstructure.Decode(spec, &newSpec); err != nil {
		return nil, err
	}

	if newSpec.Region == "" {
		newSpec.Region = client.DefaultRegion
	}

	status, err := newSpec.versionStatus()
	if err != nil {
		return nil, err
	}

	newFilter := newSpec.VersionFilter
	if newFilter.IsZero() {
		newFilter.Kind = version.SEMVERVERSIONKIND
		newFilter.Pattern = "*"
	}
	newFilter, err = newFilter.Init()
	if err != nil {
		return nil, fmt.Errorf("invalid versionfilter: %w", err)
	}

	cfg, err := client.LoadConfig(context.Background(), newSpec.Spec)
	if err != nil {
		return nil, err
	}

	return &EKSVersion{
		Spec:          newSpec,
		versionFilter: newFilter,
		versionStatus: status,
		apiClient:     eks.NewFromConfig(cfg),
	}, nil
}

// Changelog returns the changelog for this resource, or nil if not supported
func (e *EKSVersion) Changelog(from, to string) *result.Changelogs {
	return nil
}

// ReportConfig returns a new configuration with only the necessary configuration fields
// to identify the resource without any sensitive information or context specific data.
func (e *EKSVersion) ReportConfig() interface{} {
	s := Spec{
		Status:        e.Spec.Status,
		DefaultOnly:   e.Spec.DefaultOnly,
		Version:       e.Spec.Version,
		VersionFilter: e.Spec.VersionFilter,
	}
	s.Region = e.Spec.Region
	s.Endpoint = e.Spec.Endpoint
	return s
}
