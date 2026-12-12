package eksaddon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestSource(t *testing.T) {
	server := newFakeEKS(t)

	tests := []struct {
		name    string
		spec    map[string]any
		want    string
		wantErr string
	}{
		{
			name: "latest version for any Kubernetes version",
			spec: map[string]any{},
			want: "v1.23.3-eksbuild.3",
		},
		{
			name: "latest version for a Kubernetes version across all pages",
			spec: map[string]any{"kubernetesversion": "1.35"},
			want: "v1.23.3-eksbuild.3",
		},
		{
			name: "default version for a Kubernetes version",
			spec: map[string]any{"kubernetesversion": "1.35", "defaultonly": true},
			want: "v1.22.4-eksbuild.14",
		},
		{
			name: "semver range sorts eksbuild numbers numerically",
			spec: map[string]any{"kubernetesversion": "1.35", "versionfilter": map[string]any{"kind": "semver", "pattern": "<1.23.3-0"}},
			want: "v1.23.2-eksbuild.12",
		},
		{
			name: "semver range on an older minor version on the second page",
			spec: map[string]any{"kubernetesversion": "1.35", "versionfilter": map[string]any{"kind": "semver", "pattern": "~1.20.0-0"}},
			want: "v1.20.5-eksbuild.1",
		},
		{
			name: "semver kind without pattern matches eksbuild versions",
			spec: map[string]any{"kubernetesversion": "1.35", "versionfilter": map[string]any{"kind": "semver"}},
			want: "v1.23.3-eksbuild.3",
		},
		{
			name: "pattern without kind is a semver range",
			spec: map[string]any{"kubernetesversion": "1.35", "versionfilter": map[string]any{"pattern": "~1.20.0-0"}},
			want: "v1.20.5-eksbuild.1",
		},
		{
			name: "latest version filter picks the newest version",
			spec: map[string]any{"kubernetesversion": "1.35", "versionfilter": map[string]any{"kind": "latest"}},
			want: "v1.23.3-eksbuild.3",
		},
		{
			name: "regex version filter picks the newest match",
			spec: map[string]any{"kubernetesversion": "1.35", "versionfilter": map[string]any{"kind": "regex", "pattern": `^v1\.21\.`}},
			want: "v1.21.2-eksbuild.2",
		},
		{
			name:    "no version matches the filter",
			spec:    map[string]any{"kubernetesversion": "1.35", "versionfilter": map[string]any{"kind": "semver", "pattern": "~2.0.0-0"}},
			wantErr: `no version of EKS add-on "vpc-cni" found`,
		},
		{
			name:    "unknown add-on",
			spec:    map[string]any{"addon": "does-not-exist"},
			wantErr: `EKS add-on "does-not-exist" not found`,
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
