package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

const (
	// localCheckoutUsage describes --local-checkout in the command help.
	localCheckoutUsage = "Every scm describing the git repository of the current directory, " +
		"as one of its git remotes tells, reads its local checkout, uncommitted changes included, instead of a fresh clone. " +
		"The branch is ignored. Other scms are cloned as usual. No report is published to Udash"
)

// addLocalCheckoutFlag registers the --local-checkout flag on a diff command. It is never
// offered on apply: the local checkout is read only.
func addLocalCheckoutFlag(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&localCheckout, "local-checkout", false, localCheckoutUsage)
}

// applyLocalCheckoutFlag points the scms describing the git repository of the current
// directory at its local checkout when --local-checkout is set.
func applyLocalCheckoutFlag() error {
	if !localCheckout {
		return nil
	}

	workingDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("reading the current directory: %w", err)
	}

	root, ok := gitgeneric.RepositoryRoot(workingDir)
	if !ok {
		return fmt.Errorf("--local-checkout: %q is not inside a git repository", workingDir)
	}

	checkout, err := scm.NewLocalCheckout(root, &gitgeneric.GoGit{})
	if err != nil {
		return fmt.Errorf("--local-checkout: %w", err)
	}

	e.Options.Pipeline.LocalCheckout = checkout

	// A report would describe the local checkout, uncommitted changes included, as the
	// remote repository.
	if !e.Options.DisableUdashReport {
		log.Debugf("not publishing reports to Udash: scms read the local checkout %q", root)
		e.Options.DisableUdashReport = true
	}

	return nil
}
