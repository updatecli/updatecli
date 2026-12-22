package policy

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source returns the version of the policy set by spec.version, or else matching the version
// filter, followed by its digest when spec.digest is set.
func (p *Policy) Source(_ context.Context, _ pathresolver.Resolver, resultSource *result.Source) error {
	policyVersion, description, err := p.sourceVersion()
	if err != nil {
		return err
	}

	m, err := p.getManifest(policyVersion, "")
	if errors.Is(err, oci.ErrNotFound) {
		return fmt.Errorf("the policy %s:%s can't be found", p.spec.Name, policyVersion)
	}
	if err != nil {
		return err
	}

	output := policyVersion
	if p.spec.Digest {
		output += "@" + m.Digest.String()
	}

	resultSource.Result = result.SUCCESS
	resultSource.Information = output
	resultSource.Description = fmt.Sprintf("Updatecli policy %s version %q %s", p.spec.Name, output, description)

	return nil
}

// sourceVersion returns the version set by spec.version, or else the latest one matching the
// version filter, with how it was chosen.
func (p *Policy) sourceVersion() (policyVersion, description string, err error) {
	if p.spec.Version != "" {
		policyVersion = oci.SplitVersion(p.spec.Version)
		if policyVersion == "" {
			return "", "", fmt.Errorf("no version of the policy %s in %q", p.spec.Name, p.spec.Version)
		}
		return policyVersion, "found", nil
	}

	repo, err := name.NewRepository(p.spec.Name)
	if err != nil {
		return "", "", fmt.Errorf("invalid policy %s: %w", p.spec.Name, err)
	}

	log.Debugf("Searching versions of the Updatecli policy %q", repo)

	tags, err := remote.List(repo, p.options...)
	if err != nil {
		return "", "", fmt.Errorf("unable to list the versions of the policy %s: %w", repo, err)
	}

	found, err := p.versionFilter.Search(tags)
	if err != nil {
		return "", "", fmt.Errorf("filtering versions: %w", err)
	}

	policyVersion = found.GetVersion()
	if policyVersion == "" {
		return "", "", fmt.Errorf("no version of the policy %s matching pattern %q", p.spec.Name, p.versionFilter.Pattern)
	}

	return policyVersion, fmt.Sprintf("found matching pattern %q", p.versionFilter.Pattern), nil
}
