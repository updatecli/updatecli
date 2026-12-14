package shell

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestShell_NewRejectsManifestWorkDir checks that a "manifest://" workdir fails clearly
// instead of running the command from a mangled directory.
func TestShell_NewRejectsManifestWorkDir(t *testing.T) {
	_, err := New(Spec{Command: "true", WorkDir: "manifest://scripts"})
	require.ErrorContains(t, err, "does not support")
}
