package cve

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Condition checks the selected packages against the requested CVE status.
func (c *CVE) Condition(ctx context.Context, source string, _ scm.ScmHandler, _ pathresolver.Resolver) (bool, string, error) {
	id := cmp.Or(c.Spec.CVE, source)
	info, err := c.lookup(ctx, id)
	if err != nil {
		return false, "", err
	}
	pass := info.status() == c.Spec.Status
	if c.Spec.Status == pending || c.Spec.Status == noFix {
		pass = info.statuses[c.Spec.Status]
	}
	return pass, fmt.Sprintf("%s on %s (expected %s): %s", id, c.Spec.Product, c.Spec.Status, strings.Join(info.details, ", ")), nil
}
