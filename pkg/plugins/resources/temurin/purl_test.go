package temurin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
	}{
		{name: "default"},
		{name: "feature version and architecture do not change the identity", spec: Spec{FeatureVersion: 21, Architecture: "aarch64"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Built directly: New queries the Adoptium api to validate the architecture.
			r := &Temurin{spec: tt.spec}

			got, err := r.Purl()
			require.NoError(t, err)
			assert.Equal(t, "pkg:generic/adoptium/temurin", got)
		})
	}
}
