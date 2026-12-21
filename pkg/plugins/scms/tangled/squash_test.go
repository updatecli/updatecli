package tangled

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/stretchr/testify/require"
)

func TestSquashRejectsWorkingBranchBehindTarget(t *testing.T) {
	dir := t.TempDir()
	g, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "directory": dir, "force": false,
		"commitmessage": map[string]any{"squash": true}}, "test")
	require.NoError(t, err)
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	defer r.Close()
	_, err = r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{g.GetURL()}})
	require.NoError(t, err)
	w, err := r.Worktree()
	require.NoError(t, err)
	author := &object.Signature{Name: "Alice", Email: "a@example.com", When: time.Now()}
	seed, err := w.Commit("initial", &git.CommitOptions{AllowEmptyCommits: true, Author: author})
	require.NoError(t, err)
	require.NoError(t, r.Storer.SetReference(plumbing.NewHashReference(tracking("main"), seed)))
	require.NoError(t, r.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, seed)))
	require.NoError(t, g.Checkout())
	require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte("v1"), 0600))
	require.NoError(t, g.Add([]string{"version"}))
	require.NoError(t, g.Commit(t.Context(), "first change"))
	working, err := commitAt(r, plumbing.NewBranchReferenceName(g.working))
	require.NoError(t, err)
	require.Equal(t, []plumbing.Hash{seed}, working.ParentHashes)
	require.NoError(t, w.Checkout(&git.CheckoutOptions{Branch: plumbing.Main}))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "upstream"), []byte("new"), 0600))
	_, err = w.Add("upstream")
	require.NoError(t, err)
	advanced, err := w.Commit("upstream", &git.CommitOptions{Author: author})
	require.NoError(t, err)
	require.NoError(t, r.Storer.SetReference(plumbing.NewHashReference(tracking("main"), advanced)))
	require.NoError(t, g.Checkout())
	require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte("v2"), 0600))
	require.NoError(t, g.Add([]string{"version"}))
	require.ErrorContains(t, g.Commit(t.Context(), "second change"), "not ahead of target")
	unchanged, err := commitAt(r, plumbing.NewBranchReferenceName(g.working))
	require.NoError(t, err)
	require.Equal(t, working.Hash, unchanged.Hash)
}
