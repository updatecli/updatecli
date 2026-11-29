package github

import (
	"context"
	"fmt"
	"strings"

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
func (g *Github) queryRef(ctx context.Context, branch string) (repositoryID, refID, headOid string, err error) {
	var q refIDQuery
	variables := map[string]interface{}{
		keyOwner:        githubv4.String(g.Spec.Owner),
		keyName:         githubv4.String(g.Spec.Repository),
		"qualifiedName": githubv4.String(fmt.Sprintf("refs/heads/%s", branch)),
	}
	if err := g.client.Query(ctx, &q, variables); err != nil {
		return "", "", "", fmt.Errorf("retrieving branch %q: %w", branch, err)
	}
	if q.Repository.Ref == nil {
		return q.Repository.ID, "", "", nil
	}
	return q.Repository.ID, q.Repository.Ref.ID, q.Repository.Ref.Target.Oid, nil
}

// commitOnSourceBranch creates a commit with fileChanges whose parent is the
// head of sourceBranch, then points workingBranch at it.
//
// createCommitOnBranch can only add a commit to the current head of a branch,
// so the commit is created on a temporary branch cut from sourceBranch. The
// working branch then moves straight from its old head to the new commit, and
// is never left without commits ahead of sourceBranch.
func (g *Github) commitOnSourceBranch(ctx context.Context, sourceBranch, workingBranch, repositoryName, commitMessage string, fileChanges *githubv4.FileChanges) (string, error) {
	repositoryID, _, sourceOid, err := g.queryRef(ctx, sourceBranch)
	if err != nil {
		return "", err
	}
	if sourceOid == "" {
		return "", fmt.Errorf("source branch %q not found", sourceBranch)
	}

	tmpBranch := workingBranch + "-updatecli-reset"
	var created createRefMutation
	if err := g.client.Mutate(ctx, &created, githubv4.CreateRefInput{
		RepositoryID: repositoryID,
		Name:         githubv4.String(fmt.Sprintf("refs/heads/%s", tmpBranch)),
		Oid:          githubv4.GitObjectID(sourceOid),
	}, nil); err != nil {
		return "", fmt.Errorf("creating temporary branch %q from %q: %w", tmpBranch, sourceBranch, err)
	}
	defer func() {
		var deleted deleteRefMutation
		if err := g.client.Mutate(ctx, &deleted, githubv4.DeleteRefInput{RefID: created.CreateRef.Ref.ID}, nil); err != nil {
			log.Warningf("failed to delete temporary branch %q: %s", tmpBranch, err)
		}
	}()

	var m commitQuery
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
		return "", fmt.Errorf("creating commit on top of %q: %w", sourceBranch, err)
	}
	oid := m.CreateCommitOnBranch.Commit.OID

	_, workingRefID, _, err := g.queryRef(ctx, workingBranch)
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
