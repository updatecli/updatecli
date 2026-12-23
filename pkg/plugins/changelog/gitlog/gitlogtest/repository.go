package gitlogtest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	gitscm "github.com/updatecli/updatecli/pkg/plugins/scms/git"
)

// NewRepository creates a repository with count commits on master, "commit 0" first, and
// returns its directory and the commit hashes, oldest first.
func NewRepository(t *testing.T, count int) (string, []string) {
	t.Helper()

	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)
	worktree, err := repository.Worktree()
	require.NoError(t, err)

	start := time.Now().Add(-time.Duration(count) * time.Hour)
	hashes := make([]string, 0, count)
	for i := range count {
		require.NoError(t, os.WriteFile(filepath.Join(directory, "file.txt"), []byte(fmt.Sprint(i)), 0o600))
		_, err = worktree.Add("file.txt")
		require.NoError(t, err)
		signature := &object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: start.Add(time.Duration(i) * time.Hour)}
		hash, err := worktree.Commit(fmt.Sprintf("commit %d\n\nbody %d", i, i), &git.CommitOptions{Author: signature, Committer: signature})
		require.NoError(t, err)
		hashes = append(hashes, hash.String())
	}

	return directory, hashes
}

// AssertReadsLocalClone checks that changelog neither reads the repository from the forge
// again, nor drops a commit that a target made in the clone and didn't push yet.
func AssertReadsLocalClone(t *testing.T, forge *Forge, repoURL string, changelog func() *result.Changelogs) {
	t.Helper()

	scm, err := gitscm.New(gitscm.Spec{URL: repoURL, Branch: "master"}, "")
	require.NoError(t, err)
	directory := scm.GetDirectory()
	require.NoError(t, scm.Checkout())
	require.NoError(t, os.WriteFile(filepath.Join(directory, "file.txt"), []byte("target"), 0o600))
	require.NoError(t, scm.Add([]string{"file.txt"}))
	require.NoError(t, scm.Commit(t.Context(), "target commit"))

	clone, err := git.PlainOpen(directory)
	require.NoError(t, err)
	before, err := clone.Head()
	require.NoError(t, err)
	requests := forge.Requests

	require.NotNil(t, changelog())

	after, err := clone.Head()
	require.NoError(t, err)
	assert.Equal(t, before.Hash(), after.Hash(), "unpushed commit")
	assert.Equal(t, requests, forge.Requests, "requests to the forge")
}
