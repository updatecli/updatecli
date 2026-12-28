package gomodule

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name    string
		module  string
		want    string
		wantErr bool
	}{
		{name: "module", module: "github.com/sirupsen/logrus", want: "pkg:golang/github.com/sirupsen/logrus"},
		{name: "major version suffix", module: "github.com/google/go-github/v2", want: "pkg:golang/github.com/google/go-github/v2"},
		{name: "case is lowered as the purl specification requires", module: "github.com/Masterminds/semver", want: "pkg:golang/github.com/masterminds/semver"},
		{name: "single segment", module: "golang.org", want: "pkg:golang/golang.org"},
		{name: "missing module", module: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := New(Spec{Module: tt.module})
			require.NoError(t, err)

			got, err := g.Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
