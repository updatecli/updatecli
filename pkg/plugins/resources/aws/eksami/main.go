package eksami

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
)

// EKSAMI retrieves Amazon EKS optimized node AMIs.
type EKSAMI struct {
	Spec      Spec
	apiClient ssmAPI
}

type ssmAPI interface {
	ssm.GetParametersByPathAPIClient
	GetParameter(context.Context, *ssm.GetParameterInput, ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

// New returns a reference to a newly initialized EKSAMI object from a Spec.
func New(spec interface{}) (*EKSAMI, error) {
	newSpec := Spec{}
	if err := mapstructure.Decode(spec, &newSpec); err != nil {
		return nil, err
	}

	if err := newSpec.Validate(); err != nil {
		return nil, err
	}

	return &EKSAMI{Spec: newSpec}, nil
}

// ssmClient returns the SSM API client, loading the AWS configuration on first use
// since updatecli may construct a resource several times without running it.
func (e *EKSAMI) ssmClient(ctx context.Context) (ssmAPI, error) {
	if e.apiClient == nil {
		cfg, err := client.LoadConfig(ctx, e.Spec.Spec)
		if err != nil {
			return nil, err
		}
		e.Spec.Region = cfg.Region
		e.apiClient = ssm.NewFromConfig(cfg)
	}
	return e.apiClient, nil
}

// Changelog returns the changelog for this resource, or nil if not supported
func (e *EKSAMI) Changelog(from, to string) *result.Changelogs {
	return nil
}

// ReportConfig returns a new configuration with only the necessary configuration fields
// to identify the resource without any sensitive information or context specific data.
func (e *EKSAMI) ReportConfig() interface{} {
	s := e.Spec
	s.AccessKey = ""
	s.SecretKey = ""
	return s
}
