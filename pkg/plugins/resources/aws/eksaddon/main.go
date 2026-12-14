package eksaddon

import (
	"cmp"
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// EKSAddon retrieves Amazon EKS add-on versions.
type EKSAddon struct {
	Spec          Spec
	versionFilter version.Filter
	apiClient     eks.DescribeAddonVersionsAPIClient
}

// New returns a reference to a newly initialized EKSAddon object from a Spec.
func New(spec interface{}) (*EKSAddon, error) {
	newSpec := Spec{}
	if err := mapstructure.Decode(spec, &newSpec); err != nil {
		return nil, err
	}

	if err := newSpec.Validate(); err != nil {
		return nil, err
	}

	newFilter := newSpec.VersionFilter
	newFilter.Kind = cmp.Or(newFilter.Kind, version.SEMVERVERSIONKIND)
	// The generic semver default "*" rejects every "-eksbuild.N" version.
	if newFilter.Kind == version.SEMVERVERSIONKIND {
		newFilter.Pattern = cmp.Or(newFilter.Pattern, anyVersionPattern)
	}
	newFilter, err := newFilter.Init()
	if err != nil {
		return nil, fmt.Errorf("invalid versionfilter: %w", err)
	}

	return &EKSAddon{
		Spec:          newSpec,
		versionFilter: newFilter,
	}, nil
}

// eksClient returns the EKS API client, loading the AWS configuration on first use
// since updatecli may construct a resource several times without running it.
func (e *EKSAddon) eksClient(ctx context.Context) (eks.DescribeAddonVersionsAPIClient, error) {
	if e.apiClient == nil {
		cfg, err := client.LoadConfig(ctx, e.Spec.Spec)
		if err != nil {
			return nil, err
		}
		e.Spec.Region = cfg.Region
		e.apiClient = eks.NewFromConfig(cfg)
	}
	return e.apiClient, nil
}

// Changelog returns the changelog for this resource, or nil if not supported
func (e *EKSAddon) Changelog(from, to string) *result.Changelogs {
	return nil
}

// ReportConfig returns a new configuration with only the necessary configuration fields
// to identify the resource without any sensitive information or context specific data.
func (e *EKSAddon) ReportConfig() interface{} {
	s := e.Spec
	s.AccessKey = ""
	s.SecretKey = ""
	return s
}
