package eksversion

import (
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

/*
"aws/eksversion" defines the specification for retrieving Amazon EKS Kubernetes versions.
It can be used as a "source" or a "condition".
*/
type Spec struct {
	client.Spec `yaml:",inline" mapstructure:",squash"`
	// "status" restricts the versions to the ones with the given support status.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// remark:
	//   * accepted values are "standard", "extended" and "unsupported", case insensitive.
	//   * when unset, versions in standard and extended support are considered.
	//   * it can't be used with "defaultonly".
	//
	// example:
	//   * status: standard
	//
	Status string `yaml:",omitempty"`
	// "defaultonly" restricts the result to the version EKS uses by default for new clusters.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   false
	//
	// remark:
	//   * it can't be used with "status".
	//
	DefaultOnly bool `yaml:",omitempty"`
	// "version" defines the Kubernetes version to check, such as "1.33".
	//
	// compatible:
	//   * condition
	//
	// default:
	//   the output of the associated source.
	//
	Version string `yaml:",omitempty"`
	// "versionfilter" defines the filter used to select the version, such as a regex, semver or latest pattern.
	//
	// compatible:
	//   * source
	//
	// default:
	//   kind: semver
	//   pattern: "*"
	//
	VersionFilter version.Filter `yaml:",omitempty"`
}

var statusValues = map[string]types.VersionStatus{
	"standard":    types.VersionStatusStandardSupport,
	"extended":    types.VersionStatusExtendedSupport,
	"unsupported": types.VersionStatusUnsupported,
}

// Validate fills in defaults and checks that the spec is accepted by the EKS API.
func (s *Spec) Validate() error {
	s.Spec.Init()

	// EKS rejects requests combining these filters.
	if s.Status != "" && s.DefaultOnly {
		return fmt.Errorf("%q and %q can't be used together", "status", "defaultonly")
	}

	if _, ok := statusValues[strings.ToLower(s.Status)]; s.Status != "" && !ok {
		return fmt.Errorf("invalid status %q, accepting one of 'standard', 'extended' or 'unsupported'", s.Status)
	}

	return nil
}

// versionStatus returns the EKS API value for the spec status, empty when unset.
func (s Spec) versionStatus() types.VersionStatus {
	return statusValues[strings.ToLower(s.Status)]
}
