package tangled

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/stretchr/testify/require"
)

// TestPublishedPatchRange checks that only a pushed working branch holding Updatecli's
// own commits can be recovered.
func TestPublishedPatchRange(t *testing.T) {
	remote, err := git.PlainInit(t.TempDir(), false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = remote.Close() })
	w, err := commitWorktree(*remote)
	require.NoError(t, err)
	seed, err := w.Commit("initial", &git.CommitOptions{AllowEmptyCommits: true, Author: &object.Signature{Name: "Alice", Email: "a@example.com", When: time.Now()}})
	require.NoError(t, err)
	require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, seed)))
	host, key := serveSSH(t, remote)
	t.Setenv("SSH_AUTH_SOCK", "")

	dir := t.TempDir()
	g, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "knot": host, "sshkeypath": key, "directory": dir}, "test")
	require.NoError(t, err)
	_, err = g.Clone()
	require.NoError(t, err)
	require.NoError(t, g.Checkout())

	expectRange := func(ok bool) (string, string) {
		t.Helper()
		base, head, got, err := g.PublishedPatchRange()
		require.NoError(t, err)
		require.Equal(t, ok, got)
		return base, head
	}

	// No commit on the working branch.
	expectRange(false)

	update := func(content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte(content), 0600))
		require.NoError(t, g.Add([]string{"version"}))
		require.NoError(t, g.Commit(t.Context(), "update version"))
	}

	// Committed but never pushed.
	update("v1")
	expectRange(false)

	_, err = g.Push()
	require.NoError(t, err)
	base, head := expectRange(true)
	require.Equal(t, seed.String(), base)
	ref, err := remote.Reference(plumbing.NewBranchReferenceName(g.working), true)
	require.NoError(t, err)
	require.Equal(t, ref.Hash().String(), head)

	// A commit with another author isn't Updatecli's work.
	r, err := git.PlainOpen(dir)
	require.NoError(t, err)
	defer r.Close()
	local, err := commitWorktree(*r)
	require.NoError(t, err)
	_, err = local.Commit("manual change", &git.CommitOptions{AllowEmptyCommits: true, Author: &object.Signature{Name: "Mallory", Email: "m@example.com", When: time.Now()}})
	require.NoError(t, err)
	_, err = g.Push()
	require.NoError(t, err)
	expectRange(false)

	// Without a working branch, a direct push has no review to recover.
	direct, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "knot": host, "sshkeypath": key, "directory": dir, "workingbranch": false}, "test")
	require.NoError(t, err)
	_, _, ok, err := direct.PublishedPatchRange()
	require.NoError(t, err)
	require.False(t, ok)
}
