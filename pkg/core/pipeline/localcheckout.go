package pipeline

import (
	"maps"
	"slices"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

// UsesLocalCheckout reports whether one of the pipeline scms reads the local checkout.
func (p *Pipeline) UsesLocalCheckout() bool {
	for _, s := range p.SCMs {
		if s.Handler != nil && scm.IsLocalCheckout(s.Handler) {
			return true
		}
	}

	return false
}

// logLocalCheckout tells, once per pipeline, which scms read the local checkout. Several scms
// of the same repository, on different branches, all read it.
func (p *Pipeline) logLocalCheckout() {
	localCheckout := p.Options.LocalCheckout
	if localCheckout == nil {
		return
	}

	for _, id := range slices.Sorted(maps.Keys(p.SCMs)) {
		handler := p.SCMs[id].Handler
		if handler == nil || !scm.IsLocalCheckout(handler) {
			continue
		}

		remote, _ := localCheckout.Match(handler)
		log.Infof("Pipeline %q: scm %q (%s) reads the local checkout %q, as its remote %q",
			p.Name, id, redact.URL(handler.GetURL()), localCheckout.Directory, remote)
	}
}
