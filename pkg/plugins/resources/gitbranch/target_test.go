package gitbranch

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// recordingGitHandler records the directory every call is made against.
type recordingGitHandler struct {
	gitgeneric.GitHandler
	branchesDir   string
	newBranchDir  string
	checkoutDir   string
	pushBranchDir string
}

func (r *recordingGitHandler) Branches(workingDir string) ([]string, error) {
	r.branchesDir = workingDir
	return []string{"main"}, nil
}

func (r *recordingGitHandler) NewBranch(branch, workingDir string) (bool, error) {
	r.newBranchDir = workingDir
	return true, nil
}

func (r *recordingGitHandler) Checkout(username, password, branch, remoteBranch, workingDir string, forceReset bool, depth *int) error {
	r.checkoutDir = workingDir
	return nil
}

func (r *recordingGitHandler) PushBranch(branch, username, password, workingDir string) error {
	r.pushBranchDir = workingDir
	return nil
}

// TestGitBranch_TargetCreatesBranchInResolvedDirectory checks that the branch is created in
// the same repository the target inspected, which is spec.path resolved from the manifest
// directory, and not in spec.path as written.
func TestGitBranch_TargetCreatesBranchInResolvedDirectory(t *testing.T) {
	handler := &recordingGitHandler{}

	gb := GitBranch{
		spec: Spec{
			Path:         "repo",
			Branch:       "feature",
			SourceBranch: "main",
		},
		nativeGitHandler: handler,
	}

	gotResult := result.Target{}
	err := gb.Target(context.Background(), "", nil, pathresolver.New(nil, "updatecli.d", pathresolver.ManifestAssets{}), false, &gotResult)
	require.NoError(t, err)

	expectedDir := filepath.Join("updatecli.d", "repo")
	assert.Equal(t, expectedDir, handler.branchesDir)
	assert.Equal(t, expectedDir, handler.newBranchDir)
	assert.Equal(t, expectedDir, handler.checkoutDir)
	assert.Equal(t, expectedDir, handler.pushBranchDir)
	assert.True(t, gotResult.Changed)
}

func TestGitBranch_TargetWithSCM(t *testing.T) {
	for _, kind := range []string{"bitbucket", "gitea", "gitlab", "stash"} {
		t.Run(kind, func(t *testing.T) {
			dir, releaseCommit := newBranchedRepository(t)
			remote, err := git.PlainOpen(dir)
			require.NoError(t, err)
			head, err := remote.Head()
			require.NoError(t, err)
			_, err = remote.CreateTag("release-2", releaseCommit, nil)
			require.NoError(t, err)

			// The clone doesn't have release-1, which already exists on the remote.
			clone := t.TempDir()
			_, err = git.PlainClone(clone, false, &git.CloneOptions{URL: dir, SingleBranch: true, ReferenceName: plumbing.Master})
			require.NoError(t, err)
			s, err := scm.New(&scm.Config{Kind: kind, Spec: map[string]any{
				"owner":      "updatecli",
				"repository": "test",
				"directory":  clone,
				"url":        "https://example.com",
				"branch":     "master",
			}}, "")
			require.NoError(t, err)

			for branch, want := range map[string]plumbing.Hash{"release-1": releaseCommit, "release-2": head.Hash()} {
				gb, err := New(Spec{Branch: branch})
				require.NoError(t, err)
				got := result.Target{}
				require.NoError(t, gb.Target(t.Context(), "", s.Handler, pathresolver.Resolver{}, false, &got))
				assert.Equal(t, branch == "release-2", got.Changed, branch)
				ref, err := remote.Reference(plumbing.NewBranchReferenceName(branch), true)
				require.NoError(t, err)
				assert.Equal(t, want, ref.Hash(), branch)
			}
			tag, err := remote.Tag("release-2")
			require.NoError(t, err)
			assert.Equal(t, releaseCommit, tag.Hash())
		})
	}
}
