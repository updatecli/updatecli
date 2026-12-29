package gitgeneric

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepositoryRoot(t *testing.T) {
	t.Run("from a subdirectory", func(t *testing.T) {
		repo := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))
		dir := filepath.Join(repo, "a", "b")
		require.NoError(t, os.MkdirAll(dir, 0o755))

		root, ok := RepositoryRoot(dir)
		assert.True(t, ok)
		assert.Equal(t, repo, root)
	})

	t.Run("in a linked worktree, where .git is a file", func(t *testing.T) {
		repo := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(repo, ".git"), []byte("gitdir: elsewhere\n"), 0o600))

		root, ok := RepositoryRoot(repo)
		assert.True(t, ok)
		assert.Equal(t, repo, root)
	})

	t.Run("outside any repository", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the home directory is read from USERPROFILE on Windows")
		}

		// The home directory stops the search, so a repository above the temporary
		// directory, if any, is never reached.
		dir := t.TempDir()
		t.Setenv("HOME", dir)

		_, ok := RepositoryRoot(dir)
		assert.False(t, ok)
	})
}
