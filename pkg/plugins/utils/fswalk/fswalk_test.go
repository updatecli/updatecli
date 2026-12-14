package fswalk

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWalkDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions do not prevent reading on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read any directory")
	}

	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	for _, dir := range []string{filepath.Join(root, "a"), locked, filepath.Join(root, "z")} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), nil, 0o600))
	}
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	walk := func(root string) ([]string, error) {
		var files []string
		err := WalkDir(root, func(path string, d fs.DirEntry) error {
			if !d.IsDir() {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		return files, err
	}

	t.Run("unreadable directory is skipped", func(t *testing.T) {
		files, err := walk(root)
		require.NoError(t, err)
		assert.Equal(t, []string{"a/file", "z/file"}, files)
	})

	t.Run("unreadable root stops the walk", func(t *testing.T) {
		_, err := walk(locked)
		assert.ErrorIs(t, err, fs.ErrPermission)
	})

	t.Run("missing root stops the walk", func(t *testing.T) {
		_, err := walk(filepath.Join(root, "missing"))
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})
}
