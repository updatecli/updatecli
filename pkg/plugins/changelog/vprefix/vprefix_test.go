package vprefix

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEqual(t *testing.T) {
	tests := []struct {
		tag, version string
		want         bool
	}{
		{tag: "v1.0.0", version: "v1.0.0", want: true},
		{tag: "v1.0.0", version: "1.0.0", want: true},
		{tag: "1.0.0", version: "v1.0.0", want: true},
		{tag: "1.0.0", version: "1.0.0", want: true},
		{tag: "v1.0.0", version: "v1.0.1"},
		{tag: "release-1.0.0", version: "1.0.0"},
	}

	for _, tt := range tests {
		t.Run(tt.tag+"_"+tt.version, func(t *testing.T) {
			assert.Equal(t, tt.want, Equal(tt.tag, tt.version))
		})
	}
}
