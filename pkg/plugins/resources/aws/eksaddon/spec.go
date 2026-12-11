package eksaddon

import (
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

/*
"aws/eksaddon" defines the specification for retrieving Amazon EKS add-on versions.
It can be used as a "source" or a "condition".
*/
type Spec struct {
	client.Spec `yaml:",inline" mapstructure:",squash"`
	// "addon" defines the name of the EKS add-on.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// example:
	//   * addon: vpc-cni
	//   * addon: coredns
	//
	Addon string `yaml:",omitempty" jsonschema:"required"`
	// "kubernetesversion" restricts the add-on versions to the ones compatible with this Kubernetes version.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   versions compatible with any Kubernetes version are considered.
	//
	// example:
	//   * kubernetesversion: "1.35"
	//
	KubernetesVersion string `yaml:",omitempty"`
	// "defaultonly" restricts the result to the add-on version EKS installs by default for "kubernetesversion".
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   false
	//
	// remark:
	//   * it requires "kubernetesversion".
	//
	DefaultOnly bool `yaml:",omitempty"`
	// "version" defines the add-on version to check, such as "v1.23.3-eksbuild.1".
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
	//   pattern: ">=0.0.0-0"
	//
	// remark:
	//   * add-on versions carry an "-eksbuild.N" suffix, which semver treats as a prerelease.
	//     A semver pattern only matches them when it contains a prerelease, such as "~1.22.0-0".
	//
	VersionFilter version.Filter `yaml:",omitempty"`
}

// anyVersionPattern is a semver pattern accepting every add-on version, "-eksbuild.N" included.
const anyVersionPattern = ">=0.0.0-0"

// Validate fills in defaults and checks that the spec is usable.
func (s *Spec) Validate() error {
	s.Init()

	if s.Addon == "" {
		return errors.New(`"addon" is required`)
	}

	if s.DefaultOnly && s.KubernetesVersion == "" {
		return fmt.Errorf("%q requires %q", "defaultonly", "kubernetesversion")
	}

	return nil
}
