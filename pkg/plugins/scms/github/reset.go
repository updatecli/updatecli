package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shurcooL/githubv4"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/scms/github/client"
)

// refIDQuery looks up the node ID of a branch, which the ref mutations need.
type refIDQuery struct {
	Repository struct {
		ID  string
		Ref *struct {
			ID     string
			Target struct {
				Oid string
			}
		} `graphql:"ref(qualifiedName: $qualifiedName)"`
	} `graphql:"repository(owner: $owner, name: $name)"`
	RateLimit RateLimit
}

// createRefMutation creates a branch and returns its node ID.
type createRefMutation struct {
	CreateRef struct {
		Ref struct {
			ID string
		}
	} `graphql:"createRef(input:$input)"`
}

// updateRefMutation moves a branch to another commit.
type updateRefMutation struct {
	UpdateRef struct {
		Ref struct {
			Name string
		}
	} `graphql:"updateRef(input:$input)"`
}

// deleteRefMutation deletes a branch.
type deleteRefMutation struct {
	DeleteRef struct {
		ClientMutationID string
	} `graphql:"deleteRef(input:$input)"`
}

// commitOnBranchInput builds the createCommitOnBranch input for a commit on
// branch whose current head is headOid.
func commitOnBranchInput(repositoryName, branch, headOid, commitMessage string, fileChanges *githubv4.FileChanges) githubv4.CreateCommitOnBranchInput {
	return githubv4.CreateCommitOnBranchInput{
		Branch: githubv4.CommittableBranch{
			RepositoryNameWithOwner: githubv4.NewString(githubv4.String(repositoryName)),
			BranchName:              githubv4.NewString(githubv4.String(fmt.Sprintf("refs/heads/%s", branch))),
		},
		ExpectedHeadOid: githubv4.GitObjectID(headOid),
		Message: githubv4.CommitMessage{
			Headline: githubv4.String(commitMessage),
		},
		FileChanges: fileChanges,
	}
}

// queryRef returns the repository node ID, and the node ID and head commit of
// branch. The branch values are empty if the branch does not exist.
func (g *Github) queryRef(ctx context.Context, branch string, retry int) (repositoryID, refID, headOid string, err error) {
	var q refIDQuery
	variables := map[string]interface{}{
		keyOwner:         githubv4.String(g.Spec.Owner),
		keyName:          githubv4.String(g.Spec.Repository),
		keyQualifiedName: githubv4.String(fmt.Sprintf("refs/heads/%s", branch)),
	}
	if err := g.client.Query(ctx, &q, variables); err != nil {
		if client.IsRateLimitError(err) {
			if retry < client.MaxRetry {
				log.Warningf("GitHub API rate limit exceeded. Retrying... (%d/%d)", retry+1, client.MaxRetry)
				q.RateLimit.Pause(ctx)
				return g.queryRef(ctx, branch, retry+1)
			}
			return "", "", "", errors.New(ErrAPIRateLimitExceededFinalAttempt)
		}
		return "", "", "", fmt.Errorf("retrieving branch %q: %w", branch, err)
	}
	if q.Repository.Ref == nil {
		return q.Repository.ID, "", "", nil
	}
	return q.Repository.ID, q.Repository.Ref.ID, q.Repository.Ref.Target.Oid, nil
}

// fastForwardWorkingBranch moves workingBranch on GitHub from remoteOid to
// localOid, the head of the local working branch, when the local branch is
// ahead of it, and returns the commit the next commit must be created on top
// of.
//
// The local working branch can be ahead of the remote one without any local
// commit. Checkout pulls the source branch into it, so a working branch left
// behind the source branch, for instance by an earlier pull request merged
// without deleting its branch, is only fast-forwarded locally. Committing on
// remoteOid would then apply files compared against the local tree to another
// tree, and the next push would force the local branch over that commit.
//
// If remoteOid isn't an ancestor of localOid in the local repository, the
// local branch isn't ahead: it hasn't caught up with a commit created just
// before, or it diverged. The commit is then created on remoteOid as before.
// Otherwise a failed update is returned as an error rather than creating the
// commit on the stale remote head. The update isn't forced, so it can't drop
// a commit pushed to the branch in the meantime either.
func (g *Github) fastForwardWorkingBranch(ctx context.Context, workingDir, workingBranch, remoteOid, localOid string) (string, error) {
	ahead, err := g.nativeGitHandler.IsAncestor(remoteOid, localOid, workingDir)
	if err != nil {
		return "", fmt.Errorf("checking whether branch %q is behind the local head %q: %w", workingBranch, localOid, err)
	}
	if !ahead {
		return remoteOid, nil
	}

	_, refID, headOid, err := g.queryRef(ctx, workingBranch, 0)
	if err != nil {
		return "", err
	}
	if refID == "" || headOid != remoteOid {
		// The branch changed since its head was read. Creating the commit
		// on remoteOid fails and CreateCommit retries with the new head.
		return remoteOid, nil
	}

	var updated updateRefMutation
	if err := g.client.Mutate(ctx, &updated, githubv4.UpdateRefInput{
		RefID: refID,
		Oid:   githubv4.GitObjectID(localOid),
		Force: githubv4.NewBoolean(false),
	}, nil); err != nil {
		return "", fmt.Errorf("fast-forwarding branch %q from %q to the local head %q: %w", workingBranch, remoteOid, localOid, err)
	}

	log.Debugf("branch %q fast-forwarded from %q to the local head %q", workingBranch, remoteOid, localOid)
	return localOid, nil
}

// commitOnSourceBranch creates a commit with fileChanges whose parent is
// sourceOid, the source branch commit the working branch was reset to, then
// points workingBranch at it.
//
// createCommitOnBranch can only add a commit to the current head of a branch,
// so the commit is created on a temporary branch cut from sourceOid. The
// working branch then moves straight from its old head to the new commit, and
// is never left without commits ahead of the source branch.
func (g *Github) commitOnSourceBranch(ctx context.Context, repositoryID, sourceOid, workingBranch, repositoryName, commitMessage string, fileChanges *githubv4.FileChanges) (string, error) {
	// A unique name, so a temporary branch left behind by a failed cleanup
	// doesn't block later runs.
	tmpBranch := fmt.Sprintf("%s-updatecli-reset-%d", workingBranch, time.Now().UnixNano())
	var created createRefMutation
	if err := g.client.Mutate(ctx, &created, githubv4.CreateRefInput{
		RepositoryID: repositoryID,
		Name:         githubv4.String(fmt.Sprintf("refs/heads/%s", tmpBranch)),
		Oid:          githubv4.GitObjectID(sourceOid),
	}, nil); err != nil {
		return "", fmt.Errorf("creating temporary branch %q from commit %q: %w", tmpBranch, sourceOid, err)
	}
	defer func() {
		// ctx may already be canceled, so clean up with our own bounded context
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		var deleted deleteRefMutation
		if err := g.client.Mutate(cleanupCtx, &deleted, githubv4.DeleteRefInput{RefID: created.CreateRef.Ref.ID}, nil); err != nil {
			log.Warningf("failed to delete temporary branch %q: %s", tmpBranch, err)
		}
	}()

	var m commitQuery
	var err error
	input := commitOnBranchInput(repositoryName, tmpBranch, sourceOid, commitMessage, fileChanges)
	for retry := 0; ; retry++ {
		err = g.client.Mutate(ctx, &m, input, nil)
		// See CreateCommit: GitHub may briefly report a stale head for a branch
		// it just created.
		if err == nil || retry >= client.MaxRetry || !strings.Contains(err.Error(), "Expected branch to point to") {
			break
		}
	}
	if err != nil {
		return "", fmt.Errorf("creating commit on top of %q: %w", sourceOid, err)
	}
	oid := m.CreateCommitOnBranch.Commit.OID

	_, workingRefID, _, err := g.queryRef(ctx, workingBranch, 0)
	if err != nil {
		return "", err
	}
	if workingRefID == "" {
		if err := g.createBranch(ctx, workingBranch, repositoryID, oid, 0); err != nil {
			return "", fmt.Errorf("creating branch %q from commit %q: %w", workingBranch, oid, err)
		}
	} else {
		var updated updateRefMutation
		if err := g.client.Mutate(ctx, &updated, githubv4.UpdateRefInput{
			RefID: workingRefID,
			Oid:   githubv4.GitObjectID(oid),
			Force: githubv4.NewBoolean(true),
		}, nil); err != nil {
			return "", fmt.Errorf("moving branch %q to commit %q: %w", workingBranch, oid, err)
		}
	}

	log.Debugf("commit created: %s", m.CreateCommitOnBranch.Commit.URL)
	return oid, nil
}
