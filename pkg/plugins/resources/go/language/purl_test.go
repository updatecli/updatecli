package language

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
		{name: "a version filter does not change the identity", spec: Spec{Version: "1.22.0"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, err := New(tt.spec)
			require.NoError(t, err)

			got, err := l.Purl()
			require.NoError(t, err)
			assert.Equal(t, "pkg:golang/stdlib", got)
		})
	}
}
