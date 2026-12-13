package eksaddon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestCondition(t *testing.T) {
	server := newFakeEKS(t)

	tests := []struct {
		name     string
		spec     map[string]any
		source   string
		wantPass bool
		wantErr  string
	}{
		{
			name:     "version from source is available",
			spec:     map[string]any{"kubernetesversion": "1.35"},
			source:   "v1.19.0-eksbuild.1",
			wantPass: true,
		},
		{
			name:     "version from spec takes precedence over source",
			spec:     map[string]any{"kubernetesversion": "1.35", "version": "v1.19.0-eksbuild.1"},
			source:   "v1.0.0-eksbuild.1",
			wantPass: true,
		},
		{
			name:     "version isn't available for the Kubernetes version",
			spec:     map[string]any{"kubernetesversion": "1.35"},
			source:   "v1.18.6-eksbuild.1",
			wantPass: false,
		},
		{
			name:     "version is available but isn't the default",
			spec:     map[string]any{"kubernetesversion": "1.35", "defaultonly": true},
			source:   "v1.23.3-eksbuild.3",
			wantPass: false,
		},
		{
			name:     "version is the default",
			spec:     map[string]any{"kubernetesversion": "1.35", "defaultonly": true},
			source:   "v1.22.4-eksbuild.14",
			wantPass: true,
		},
		{
			name:    "unknown add-on",
			spec:    map[string]any{"addon": "does-not-exist"},
			source:  "v1.0.0-eksbuild.1",
			wantErr: `EKS add-on "does-not-exist" not found`,
		},
		{
			name:     "Kubernetes version not supported by EKS yet",
			spec:     map[string]any{"kubernetesversion": "1.99"},
			source:   "v1.19.0-eksbuild.1",
			wantPass: false,
		},
		{
			name:    "unknown add-on with a Kubernetes version",
			spec:    map[string]any{"addon": "does-not-exist", "kubernetesversion": "1.35"},
			source:  "v1.0.0-eksbuild.1",
			wantErr: `EKS add-on "does-not-exist" not found`,
		},
		{
			name:    "no version to check",
			wantErr: "no version to check",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(newTestSpec(server.URL, tt.spec))
			require.NoError(t, err)

			pass, _, err := e.Condition(context.Background(), tt.source, nil, pathresolver.Resolver{})
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantPass, pass)
		})
	}
}
