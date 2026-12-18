package gomod

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
		want string
	}{
		{name: "go directive", spec: Spec{}, want: "pkg:golang/stdlib"},
		{name: "module", spec: Spec{Module: "github.com/sirupsen/logrus"}, want: "pkg:golang/github.com/sirupsen/logrus"},
		{name: "major version suffix", spec: Spec{Module: "github.com/google/go-github/v2", File: "tools/go.mod"}, want: "pkg:golang/github.com/google/go-github/v2"},
		{name: "replace directive, replacement unknown before reading go.mod", spec: Spec{Module: "github.com/sirupsen/logrus", Replace: true}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := New(tt.spec)
			require.NoError(t, err)

			got, err := g.Purl()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
