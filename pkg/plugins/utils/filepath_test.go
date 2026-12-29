package utils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFindFilesMatchingPathPattern tests FindFilesMatchingPathPattern function
func TestFindFilesMatchingPathPattern(t *testing.T) {
	testdata := []struct {
		filepath           string
		expectedFoundFiles []string
	}{
		{
			filepath: "*_test.go",
			expectedFoundFiles: []string{
				"fileoperations_test.go",
				"filepath_test.go",
			},
		},
		{
			filepath: "filepath_?est.go",
			expectedFoundFiles: []string{
				"filepath_test.go",
			},
		},
		{
			filepath: "*.go",
			expectedFoundFiles: []string{
				"fileoperations.go",
				"fileoperations_test.go",
				"filepath.go",
				"filepath_test.go",
			},
		},
		{
			filepath:           "*.nomatch",
			expectedFoundFiles: []string{},
		},
	}

	for _, data := range testdata {
		t.Run(data.filepath, func(t *testing.T) {
			gotFoundFiles, err := FindFilesMatchingPathPattern("", data.filepath)
			assert.NoError(t, err)
			assert.Equal(t, data.expectedFoundFiles, gotFoundFiles)
		})
	}
}

func TestFindFilesMatchingPathPatternAbsolute(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.yaml", "b.yaml", "c.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600))
	}
	got, err := FindFilesMatchingPathPattern("", filepath.Join(dir, "*.yaml"))
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(dir, "a.yaml"), filepath.Join(dir, "b.yaml")}, got)
}
