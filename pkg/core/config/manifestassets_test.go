package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// TestConfig_ManifestAssets covers where the "manifest://" paths of a manifest resolve
// and the root they must stay within.
func TestConfig_ManifestAssets(t *testing.T) {
	t.Run("generated in memory", func(t *testing.T) {
		assert.Equal(t, pathresolver.ManifestAssets{}, (&Config{}).ManifestAssets())
	})

	t.Run("inside a git repository", func(t *testing.T) {
		repo := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))
		manifestDir := filepath.Join(repo, "policy", "updatecli.d")
		require.NoError(t, os.MkdirAll(manifestDir, 0o755))

		got := (&Config{filename: filepath.Join(manifestDir, "default.yaml")}).ManifestAssets()
		assert.Equal(t, pathresolver.ManifestAssets{Dir: manifestDir, Root: repo}, got)
	})

	t.Run("in a git worktree, where .git is a file", func(t *testing.T) {
		repo := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(repo, ".git"), []byte("gitdir: elsewhere\n"), 0o600))
		manifestDir := filepath.Join(repo, "updatecli.d")
		require.NoError(t, os.MkdirAll(manifestDir, 0o755))

		got := (&Config{filename: filepath.Join(manifestDir, "default.yaml")}).ManifestAssets()
		assert.Equal(t, repo, got.Root)
	})

	t.Run("relative manifest path", func(t *testing.T) {
		got := (&Config{filename: filepath.Join("testdata", "default.yaml")}).ManifestAssets()

		wd, err := os.Getwd()
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(wd, "testdata"), got.Dir)
		assert.True(t, filepath.IsAbs(got.Root))
	})
}
