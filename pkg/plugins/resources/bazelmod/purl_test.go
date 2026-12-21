package bazelmod

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	b, err := New(Spec{File: "MODULE.bazel", Module: "rules_go"})
	require.NoError(t, err)

	got, err := b.Purl()
	require.NoError(t, err)
	assert.Equal(t, "pkg:bazel/rules_go", got)
}
