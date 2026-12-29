package mergerequest

import (
	"context"
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	gitlabapi "gitlab.com/gitlab-org/api/client-go"
)

// findExistingMR queries a remote GitLab instance to know if a pullrequest already exists.
func (g *Gitlab) findExistingMR() (mr *gitlabapi.BasicMergeRequest, err error) {
	ctx := context.Background()
	// Timeout api query after 30sec
	ctx, cancelList := context.WithTimeout(ctx, gitlabRequestTimeout)
	defer cancelList()

	const perPage = 30
	var page int64

	for {
		optsList := gitlabapi.ListProjectMergeRequestsOptions{
			SourceBranch: &g.SourceBranch,
			TargetBranch: &g.TargetBranch,
			State:        gitlabapi.Ptr("opened"),
			ListOptions: gitlabapi.ListOptions{
				Page:    page,
				PerPage: perPage,
			},
		}

		mergeRequests, resp, err := g.client.MergeRequests.ListProjectMergeRequests(
			g.getPID(),
			&optsList,
			gitlabapi.WithContext(ctx),
		)

		if err != nil {
			return nil, fmt.Errorf("list mrs failed with error %w", err)
		}

		page = resp.NextPage

		for _, mr := range mergeRequests {
			if mr.SourceBranch == g.SourceBranch &&
				mr.TargetBranch == g.TargetBranch &&
				mr.State == "opened" {

				log.Infof("%s GitLab merge request detected at:\n\t%s",
					result.SUCCESS,
					mr.WebURL)

				return mr, nil
			}
		}
		if page == 0 {
			break
		}
	}

	return nil, nil
}

// isRemoteBranchesExist queries a remote GitLab instance to know if both the pull-request source branch and the target branch exist.
func (g *Gitlab) isRemoteBranchesExist() (bool, error) {

	var sourceBranch string
	var targetBranch string
	var owner string
	var repository string

	if g.scm != nil {
		_, sourceBranch, targetBranch = g.scm.GetBranches()
		owner = g.scm.Spec.Owner
		repository = g.scm.Spec.Repository
	}

	if len(g.spec.SourceBranch) > 0 {
		sourceBranch = g.spec.SourceBranch
	}

	if len(g.spec.TargetBranch) > 0 {
		targetBranch = g.spec.TargetBranch
	}

	if len(g.spec.Owner) > 0 {
		owner = g.spec.Owner
	}

	if len(g.spec.Repository) > 0 {
		repository = g.spec.Repository
	}

	// Each branch is looked up by name instead of searched in the list of branches,
	// as GitLab caches that list for 30 seconds, so it may miss a branch just pushed.
	foundRemoteSourceBranch, err := g.isRemoteBranchExist(sourceBranch)
	if err != nil {
		return false, err
	}

	foundRemoteTargetBranch, err := g.isRemoteBranchExist(targetBranch)
	if err != nil {
		return false, err
	}

	if !foundRemoteSourceBranch {
		log.Debugf("Branch %q not found on remote repository %s/%s",
			sourceBranch,
			owner,
			repository)
	}

	if !foundRemoteTargetBranch {
		log.Debugf("Branch %q not found on remote repository %s/%s",
			targetBranch,
			owner,
			repository)
	}

	return foundRemoteSourceBranch && foundRemoteTargetBranch, nil
}

// isRemoteBranchExist queries a remote GitLab instance to know if a branch exists.
func (g *Gitlab) isRemoteBranchExist(branch string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitlabRequestTimeout)
	defer cancel()

	_, _, err := g.client.Branches.GetBranch(g.getPID(), branch, gitlabapi.WithContext(ctx))
	if errors.Is(err, gitlabapi.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get branch %q: %w", branch, err)
	}

	return true, nil
}

// inheritFromScm retrieve missing GitLab settings from the GitLab scm object.
func (g *Gitlab) inheritFromScm() {

	if g.scm != nil {
		_, g.SourceBranch, g.TargetBranch = g.scm.GetBranches()
		g.Owner = g.scm.Spec.Owner
		g.Repository = g.scm.Spec.Repository
	}

	if len(g.spec.SourceBranch) > 0 {
		g.SourceBranch = g.spec.SourceBranch
	}

	if len(g.spec.TargetBranch) > 0 {
		g.TargetBranch = g.spec.TargetBranch
	}

	if len(g.spec.Owner) > 0 {
		g.Owner = g.spec.Owner
	}

	if len(g.spec.Repository) > 0 {
		g.Repository = g.spec.Repository
	}
}
