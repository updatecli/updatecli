package engine

import (
	"fmt"
)

// checkLocalCheckout fails when the run reads a local checkout but no scm of any pipeline
// describes its repository. Pipelines without scm already read local files, so the run would
// silently clone everything, which usually means Updatecli runs from the wrong directory.
func (e *Engine) checkLocalCheckout() error {
	localCheckout := e.Options.Pipeline.LocalCheckout
	if localCheckout == nil {
		return nil
	}

	hasScm := false
	for _, p := range e.Pipelines {
		if p.UsesLocalCheckout() {
			return nil
		}

		for _, s := range p.SCMs {
			hasScm = hasScm || s.Handler != nil
		}
	}

	// Without any manifest, the default autodiscovery crawlers would run, and they have no
	// scm either.
	if !hasScm {
		return fmt.Errorf("--local-checkout needs a manifest declaring an scm for the git repository %q, but no manifest loaded declares any scm",
			localCheckout.Directory)
	}

	return fmt.Errorf("no scm describes the git repository of the local checkout %q: compare the scm urls with its remotes (git remote -v)",
		localCheckout.Directory)
}
