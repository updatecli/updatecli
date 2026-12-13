package eksami

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestSource(t *testing.T) {
	server := newFakeSSM(t)

	tests := []struct {
		name    string
		spec    map[string]any
		want    string
		wantErr string
	}{
		{
			name: "recommended image ID for the default architecture",
			spec: map[string]any{},
			want: "ami-03cfcaf12cc7354bc",
		},
		{
			name: "recommended image ID for arm64",
			spec: map[string]any{"architecture": "arm64"},
			want: "ami-082b9de644cdac0bf",
		},
		{
			name: "recommended release version",
			spec: map[string]any{"architecture": "arm64", "output": "releaseversion"},
			want: "1.35.11-20261204",
		},
		{
			name: "recommended image name",
			spec: map[string]any{"architecture": "arm64", "output": "imagename"},
			want: "amazon-eks-node-al2023-arm64-standard-1.35-v20261204",
		},
		{
			name:    "no AMI published for the Kubernetes version",
			spec:    map[string]any{"kubernetesversion": "1.99"},
			wantErr: `no EKS optimized AMI found for Kubernetes 1.99`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(newTestSpec(server.URL, tt.spec))
			require.NoError(t, err)

			got := result.Source{}
			err = e.Source(context.Background(), pathresolver.Resolver{}, &got)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, result.SUCCESS, got.Result)
			assert.Equal(t, tt.want, got.Information)
		})
	}
}
