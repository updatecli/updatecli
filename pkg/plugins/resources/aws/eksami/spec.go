package eksami

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
)

/*
"aws/eksami" defines the specification for retrieving the Amazon EKS optimized
Amazon Linux 2023 node AMI from the public SSM parameters published by AWS.
It can be used as a "source" or a "condition".
*/
type Spec struct {
	client.Spec `yaml:",inline" mapstructure:",squash"`
	// "kubernetesversion" defines the Kubernetes version the AMI is built for.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// example:
	//   * kubernetesversion: "1.35"
	//
	KubernetesVersion string `yaml:",omitempty" jsonschema:"required"`
	// "architecture" defines the CPU architecture of the AMI.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   x86_64
	//
	// remark:
	//   * accepted values are "x86_64" and "arm64".
	//
	Architecture string `yaml:",omitempty"`
	// "variant" defines the AMI variant.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   standard
	//
	// remark:
	//   * accepted values are "standard", "nvidia" and "neuron".
	//   * not every variant is published for every architecture.
	//
	Variant string `yaml:",omitempty"`
	// "output" defines which AMI attribute is returned and checked.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   imageid
	//
	// remark:
	//   * accepted values are "imageid" (ami-0123456789abcdef0), "imagename"
	//     (amazon-eks-node-al2023-x86_64-standard-1.35-v20261204) and
	//     "releaseversion" (1.35.11-20261204), the value of aws_eks_node_group.release_version.
	//
	Output string `yaml:",omitempty"`
	// "version" defines the value to check, matching "output".
	//
	// compatible:
	//   * condition
	//
	// default:
	//   the output of the associated source.
	//
	Version string `yaml:",omitempty"`
}

const (
	outputImageID        = "imageid"
	outputImageName      = "imagename"
	outputReleaseVersion = "releaseversion"
)

var (
	// kubernetesVersionRegex keeps "kubernetesversion" a single SSM path segment.
	kubernetesVersionRegex = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
	architectures          = []string{"x86_64", "arm64"}
	variants               = []string{"standard", "nvidia", "neuron"}
	outputs                = []string{outputImageID, outputImageName, outputReleaseVersion}
)

// Validate fills in defaults and checks that the spec is usable.
func (s *Spec) Validate() error {
	if s.Architecture == "" {
		s.Architecture = "x86_64"
	}
	if s.Variant == "" {
		s.Variant = "standard"
	}
	if s.Output == "" {
		s.Output = outputImageID
	}

	if s.KubernetesVersion == "" {
		return errors.New(`"kubernetesversion" is required`)
	}
	if !kubernetesVersionRegex.MatchString(s.KubernetesVersion) {
		return fmt.Errorf(`invalid kubernetesversion %q, expecting "<major>.<minor>" such as "1.35"`, s.KubernetesVersion)
	}
	if !slices.Contains(architectures, s.Architecture) {
		return fmt.Errorf("invalid architecture %q, accepted values are %q", s.Architecture, architectures)
	}
	if !slices.Contains(variants, s.Variant) {
		return fmt.Errorf("invalid variant %q, accepted values are %q", s.Variant, variants)
	}
	if !slices.Contains(outputs, s.Output) {
		return fmt.Errorf("invalid output %q, accepted values are %q", s.Output, outputs)
	}

	return nil
}
