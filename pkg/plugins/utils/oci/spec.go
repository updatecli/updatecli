package oci

import (
	"fmt"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/updatecli/updatecli/pkg/plugins/utils/docker"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// Spec holds the fields shared by the resource kinds of OCI artifacts. A kind embeds it with
// `yaml:",inline" mapstructure:",squash"` so its fields sit next to the kind's own fields.
type Spec struct {
	// "name" defines the artifact repository, without version or digest.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// example:
	//   * name: ghcr.io/updatecli/policies/autodiscovery/golang
	//
	Name string `yaml:",omitempty" jsonschema:"required"`
	// "version" defines the artifact version to retrieve or check.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   with a source, the version matching "versionfilter".
	//   with a condition, the output of the associated source.
	//
	// remark:
	//   * with a source, "versionfilter" is ignored and the source checks the version exists,
	//     which is useful to retrieve the digest of a version found by another source.
	//   * it accepts "<version>" or "<version>@sha256:<digest>". With a digest, the condition
	//     also checks the version still has that digest.
	//
	// example:
	//   * version: 0.15.0
	//   * version: '{{ source "version" }}'
	//
	Version string `yaml:",omitempty"`
	// "versionfilter" defines the version pattern and its kind, such as regex, semver or latest.
	//
	// compatible:
	//   * source
	//
	// default:
	//   kind: semver
	//
	VersionFilter version.Filter `yaml:",omitempty"`
	// "digest" appends the digest of the artifact version to the source output.
	//
	// compatible:
	//   * source
	//
	// default:
	//   false
	//
	// remark:
	//   * when false, the source returns "<version>".
	//   * when true, the source returns "<version>@sha256:<digest>".
	//
	Digest                bool `yaml:",omitempty"`
	docker.InlineKeyChain `yaml:",inline" mapstructure:",squash"`
}

// Validate returns an error naming the resource kind if the spec is invalid.
func (s Spec) Validate(kind string) error {
	if s.Name == "" {
		return fmt.Errorf("validation error in the resource of kind %q: `spec.name` is required", kind)
	}

	// A repository name holds no version nor digest. Neither the name nor the parser error,
	// which quotes it, is shown: a name with credentials would reach the logs.
	if _, err := name.NewRepository(s.Name); err != nil {
		return fmt.Errorf("validation error in the resource of kind %q: invalid `spec.name`, which must be a repository such as ghcr.io/owner/name, without version, digest or credentials", kind)
	}

	return s.InlineKeyChain.Validate()
}

// Filter returns the initialized version filter, semver when the spec sets no kind.
func (s Spec) Filter() (version.Filter, error) {
	filter := s.VersionFilter
	if filter.Kind == "" {
		filter.Kind = version.SEMVERVERSIONKIND
	}

	return filter.Init()
}

// ReportConfig returns the spec without credentials, for report configurations.
func (s Spec) ReportConfig() Spec {
	return Spec{
		Name:          s.Name,
		Version:       s.Version,
		VersionFilter: s.VersionFilter,
		Digest:        s.Digest,
	}
}
