package registry

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPolicyRootDir checks that a file of a pulled policy maps to the policy root, and that
// any other path does not.
func TestPolicyRootDir(t *testing.T) {
	policyRoot := filepath.Join(getReferencePath("sha256:abc123")...)

	got, ok := PolicyRootDir(filepath.Join(policyRoot, "updatecli.d", "default.yaml"))
	assert.True(t, ok)
	assert.Equal(t, policyRoot, got)

	got, ok = PolicyRootDir(filepath.Join(policyRoot, "assets", "nested", "file.yaml"))
	assert.True(t, ok)
	assert.Equal(t, policyRoot, got)

	_, ok = PolicyRootDir(filepath.Join(getReferencePath("")...))
	assert.False(t, ok, "the store itself is not a policy")

	_, ok = PolicyRootDir(filepath.Join("updatecli.d", "default.yaml"))
	assert.False(t, ok, "a local manifest is not a pulled policy")
}
