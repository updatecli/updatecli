package eksami

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestCondition(t *testing.T) {
	server := newFakeSSM(t)

	tests := []struct {
		name     string
		spec     map[string]any
		source   string
		wantPass bool
		wantErr  string
	}{
		{
			name:     "recommended image ID from source",
			spec:     map[string]any{"architecture": "arm64"},
			source:   "ami-082b9de644cdac0bf",
			wantPass: true,
		},
		{
			name:     "older release version on a later page is still published",
			spec:     map[string]any{"architecture": "arm64", "output": "releaseversion"},
			source:   "1.35.0-20260114",
			wantPass: true,
		},
		{
			name:     "version from spec takes precedence over source",
			spec:     map[string]any{"output": "imagename", "version": "amazon-eks-node-al2023-x86_64-standard-1.35-v20260318"},
			source:   "nope",
			wantPass: true,
		},
		{
			name:     "image ID of another architecture",
			spec:     map[string]any{},
			source:   "ami-082b9de644cdac0bf",
			wantPass: false,
		},
		{
			name:     "release version checked against image IDs",
			spec:     map[string]any{"architecture": "arm64"},
			source:   "1.35.11-20261204",
			wantPass: false,
		},
		{
			name:    "no AMI published for the Kubernetes version",
			spec:    map[string]any{"kubernetesversion": "1.99"},
			source:  "ami-082b9de644cdac0bf",
			wantErr: `no EKS optimized AMI found for Kubernetes 1.99`,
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
