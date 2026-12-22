package policy

import (
	"context"
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Condition checks a policy version is published, and still has the digest given with it.
func (p *Policy) Condition(_ context.Context, source string, scm scm.ScmHandler, _ pathresolver.Resolver) (pass bool, message string, err error) {
	if scm != nil {
		log.Warningf("SCM configuration is not supported for condition of kind updatecli/policy. Remove the `scm` directive from condition to remove this warning message")
	}

	value := source
	if p.spec.Version != "" {
		value = p.spec.Version
	}

	policyVersion := oci.SplitVersion(value)
	if policyVersion == "" {
		return false, "", fmt.Errorf("no version of the policy %s to check in %q", p.spec.Name, value)
	}

	m, err := p.getManifest(policyVersion, "")
	if errors.Is(err, oci.ErrNotFound) {
		return false, fmt.Sprintf("Updatecli policy %s:%s not found", p.spec.Name, policyVersion), nil
	}
	if err != nil {
		return false, "", err
	}

	if digest := oci.SplitDigest(value); digest != "" && digest != m.Digest.String() {
		return false, fmt.Sprintf("Updatecli policy %s:%s has digest %s, not %s", p.spec.Name, policyVersion, m.Digest, digest), nil
	}

	return true, fmt.Sprintf("Updatecli policy %s:%s found", p.spec.Name, policyVersion), nil
}
