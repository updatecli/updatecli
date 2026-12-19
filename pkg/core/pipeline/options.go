package pipeline

import (
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
)

// Options hold target parameters

type Options struct {
	Target target.Options
	// DisableChangelog disables changelog retrieval for targets.
	DisableChangelog bool
	// VulnerabilityScan enables looking up on osv.dev the known vulnerabilities of the packages
	// targets update, for sources reporting a package URL.
	VulnerabilityScan bool
	// LocalCheckout, when set, makes every scm describing its repository read it in place of
	// a fresh clone. Only updatecli diff sets it: the local checkout is read only.
	LocalCheckout *scm.LocalCheckout
}
