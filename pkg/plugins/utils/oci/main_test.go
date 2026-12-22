package oci

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitVersion(t *testing.T) {
	testdata := map[string]string{
		"0.5.0":                                  "0.5.0",
		"0.5.0@sha256:abc":                       "0.5.0",
		"@sha256:abc":                            "",
		"ghcr.io/owner/policy:1.2.3":             "1.2.3",
		"localhost:5000/policy:1.2.3@sha256:abc": "1.2.3",
		"localhost:5000/policy":                  "",
		"":                                       "",
	}

	for value, expected := range testdata {
		assert.Equal(t, expected, SplitVersion(value), value)
	}
}

func TestSplitDigest(t *testing.T) {
	assert.Equal(t, "sha256:abc", SplitDigest("0.5.0@sha256:abc"))
	assert.Equal(t, "", SplitDigest("0.5.0"))
}

func TestValidateHidesName(t *testing.T) {
	err := Spec{Name: "user:secret@ghcr.io/policy"}.Validate("test")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
}
