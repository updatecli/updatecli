package policy

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-viper/mapstructure/v2"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/registry"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

const (
	// kind is the resource kind, used in error messages.
	kind string = "updatecli/policy"
)

/*
"updatecli/policy" defines the specification for retrieving the versions of an Updatecli policy
published to an OCI registry.
It can be used as a "source" or a "condition".
*/
type Spec struct {
	oci.Spec `yaml:",inline" mapstructure:",squash"`
}

// Policy defines a resource of kind "updatecli/policy"
type Policy struct {
	spec    Spec
	options []remote.Option
	// versionFilter holds the "valid" version.filter, that might be different than the user-specified filter (Spec.VersionFilter)
	versionFilter version.Filter
}

// New returns a reference to a newly initialized Policy object from a Spec
// or an error if the provided Spec triggers a validation error.
func New(spec interface{}) (*Policy, error) {
	newSpec := Spec{}

	if err := mapstructure.Decode(spec, &newSpec); err != nil {
		return nil, err
	}

	if err := newSpec.Validate(kind); err != nil {
		return nil, err
	}

	newFilter, err := newSpec.Filter()
	if err != nil {
		return nil, err
	}

	return &Policy{
		spec:          newSpec,
		versionFilter: newFilter,
		options:       oci.Options(newSpec.InlineKeyChain),
	}, nil
}

// Target is not supported
func (p *Policy) Target(_ context.Context, _ string, _ scm.ScmHandler, _ pathresolver.Resolver, _ bool, _ *result.Target) error {
	return errors.New("target not supported for the resource of kind 'updatecli/policy'")
}

// ReportConfig returns a new configuration with only the necessary configuration fields
// to identify the resource without any sensitive information or context specific data.
func (p *Policy) ReportConfig() interface{} {
	return Spec{Spec: p.spec.ReportConfig()}
}

// Purl returns the package URL of the policy, without version.
func (p *Policy) Purl() (string, error) {
	return oci.Purl(p.spec.Name)
}

// getManifest returns the manifest of a policy version, or when digest is set, the manifest with
// that digest. It returns oci.ErrNotFound when the registry doesn't hold it, and an error when the
// artifact isn't an Updatecli policy.
func (p *Policy) getManifest(policyVersion, digest string) (*oci.Manifest, error) {
	reference := p.spec.Name + ":" + policyVersion
	if digest != "" {
		reference = p.spec.Name + "@" + digest
	}

	ref, err := name.ParseReference(reference)
	if err != nil {
		return nil, fmt.Errorf("invalid policy version %s: %w", reference, err)
	}

	m, err := oci.GetManifest(ref, p.options...)
	if err != nil {
		return nil, err
	}

	if m.ArtifactType != registry.PolicyArtifactType {
		return nil, fmt.Errorf("%s isn't an Updatecli policy: artifact type %q, expected %q", ref.Name(), m.ArtifactType, registry.PolicyArtifactType)
	}

	return m, nil
}
