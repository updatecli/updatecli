package oci

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	testdata := []struct {
		reference string
		want      string
		wantErr   bool
	}{
		{
			reference: "ghcr.io/updatecli/policies/autodiscovery/golang",
			want:      "pkg:oci/golang?repository_url=ghcr.io%2Fupdatecli%2Fpolicies%2Fautodiscovery%2Fgolang",
		},
		{
			reference: "ghcr.io/updatecli/policies/autodiscovery/golang:0.15.0@sha256:5adf7d6361895c0452f248d2b823ae56c4c44e4c2bb3bc0edd011c2fd5abd61b",
			want:      "pkg:oci/golang?repository_url=ghcr.io%2Fupdatecli%2Fpolicies%2Fautodiscovery%2Fgolang",
		},
		{
			reference: "alpine",
			want:      "pkg:oci/alpine?repository_url=index.docker.io%2Flibrary%2Falpine",
		},
		{reference: "localhost:5000/policies/golang", want: ""},
		{reference: "user:secret@ghcr.io/policy", wantErr: true},
	}

	for _, tt := range testdata {
		t.Run(tt.reference, func(t *testing.T) {
			got, err := Purl(tt.reference)
			if tt.wantErr {
				require.Error(t, err)
				assert.NotContains(t, err.Error(), "secret")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
