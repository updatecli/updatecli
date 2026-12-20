package pipeline

import (
	"fmt"
	"slices"

	"github.com/updatecli/updatecli/pkg/plugins/scms/tangled"
)

var (
	// tangledIncompatibleResourceKinds lists the resources reading an scm checkout with
	// go-git v5, which can't open the SHA-256 repositories Tangled creates.
	tangledIncompatibleResourceKinds = []string{"gitbranch", "gitcommit", "gittag"}
)

// checkScmCompatibility returns an error when a resource of kind can't read the checkout
// of the scm identified by scmID.
func (p *Pipeline) checkScmCompatibility(resourceType, resourceID, kind, scmID string) error {
	if scmID == "" {
		return nil
	}

	sc, ok := p.SCMs[scmID]
	if !ok || sc.Config == nil {
		return nil
	}

	if sc.Config.Kind == tangled.Kind && slices.Contains(tangledIncompatibleResourceKinds, kind) {
		return fmt.Errorf("%s %q of kind %q can't use the scm %q of kind %q, use %q or %q instead",
			resourceType, resourceID, kind, scmID, tangled.Kind, "tangled/branch", "tangled/tag")
	}

	return nil
}

// checkScmCompatibilities checks every source, condition and target of the configuration.
func (p *Pipeline) checkScmCompatibilities() error {
	for id, s := range p.Config.Spec.Sources {
		if err := p.checkScmCompatibility("source", id, s.Kind, s.SCMID); err != nil {
			return err
		}
	}

	for id, c := range p.Config.Spec.Conditions {
		if err := p.checkScmCompatibility("condition", id, c.Kind, c.SCMID); err != nil {
			return err
		}
	}

	for id, t := range p.Config.Spec.Targets {
		if err := p.checkScmCompatibility("target", id, t.Kind, t.SCMID); err != nil {
			return err
		}
	}

	return nil
}
