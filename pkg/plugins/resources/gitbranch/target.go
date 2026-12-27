package gitbranch

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Target creates and pushes a git branch based on the SCM configuration.
func (gb *GitBranch) Target(_ context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver, dryRun bool, resultTarget *result.Target) (err error) {

	if scm != nil && (gb.spec.Path != "" || gb.spec.URL != "") {
		return fmt.Errorf("a gitbranch target cannot use scmid together with path or url")
	}

	if gb.spec.URL != "" {
		gb.directory, err = gb.clone()
		if err != nil {
			return err
		}
	} else if gb.spec.Path != "" {
		gb.directory = pathResolver.JoinManifest(gb.spec.Path)
	} else if scm != nil {
		gb.directory = scm.GetDirectory()
	}

	if gb.directory == "" {
		log.Errorf("unknown Git working directory. Did you specify one of `spec.URL`, `scmid` or a `spec.path`?")
		return fmt.Errorf("unknown Git working directory")
	}

	if gb.spec.SourceBranch == "" && scm == nil {
		return fmt.Errorf("source branch is required")
	}

	gb.branch = source
	if gb.spec.Branch != "" {
		gb.branch = gb.spec.Branch
	}

	if gb.branch == "" {
		return fmt.Errorf("empty branch specified")
	}
	if err := plumbing.NewBranchReferenceName(gb.branch).Validate(); err != nil {
		return fmt.Errorf("invalid branch name %q: %w", gb.branch, err)
	}

	resultTarget.NewInformation = gb.branch
	found, err := gb.branchExists(scm)
	if err != nil {
		return err
	}
	if found {
		resultTarget.Result = result.SUCCESS
		resultTarget.Information = gb.branch
		resultTarget.Description = fmt.Sprintf("git branch %q already exists", gb.branch)
		return nil
	}

	resultTarget.Result = result.ATTENTION
	resultTarget.Changed = true
	if dryRun {
		resultTarget.Description = fmt.Sprintf("git branch %q should be created", gb.branch)
		return nil
	}

	resultTarget.Changed, err = gb.nativeGitHandler.NewBranch(gb.branch, gb.directory)
	if err != nil || !resultTarget.Changed {
		return err
	}

	if scm == nil {
		if err = gb.nativeGitHandler.Checkout(gb.spec.Username, gb.spec.Password, gb.spec.SourceBranch, gb.branch, gb.directory, false, gb.spec.Depth); err != nil {
			log.Errorf("Git checkout branch error: %s", err)
			return err
		}
		err = gb.nativeGitHandler.PushBranch(gb.branch, gb.spec.Username, gb.spec.Password, gb.directory)
	} else {
		err = scm.PushBranch(gb.branch)
	}
	if err != nil {
		return fmt.Errorf("pushing git branch %q: %w", gb.branch, err)
	}

	resultTarget.Description = fmt.Sprintf("git branch %q created and pushed", gb.branch)

	return nil
}

func (gb *GitBranch) branchExists(s scm.ScmHandler) (bool, error) {
	// A single branch clone can be missing a branch that already exists on the remote.
	if s != nil && !scm.IsLocalCheckout(s) {
		return s.IsRemoteBranchExist(gb.branch)
	}

	branches, err := gb.nativeGitHandler.Branches(gb.directory)
	return slices.Contains(branches, gb.branch), err
}
