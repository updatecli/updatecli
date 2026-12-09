package eksversion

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
			source:   "1.32",
			wantPass: true,
		},
		{
			name:     "version from spec takes precedence over source",
			spec:     map[string]any{"version": "1.32"},
			source:   "1.10",
			wantPass: true,
		},
		{
			name:     "version isn't available",
			source:   "1.10",
			wantPass: false,
		},
		{
			name:     "version is available but not in the requested status",
			spec:     map[string]any{"status": "standard"},
			source:   "1.32",
			wantPass: false,
		},
		{
			name:     "version is in the requested status",
			spec:     map[string]any{"status": "unsupported"},
			source:   "1.23",
			wantPass: true,
		},
		{
			name:     "version is available but isn't the default",
			spec:     map[string]any{"defaultonly": true},
			source:   "1.32",
			wantPass: false,
		},
		{
			name:     "default version",
			spec:     map[string]any{"defaultonly": true},
			source:   "1.37",
			wantPass: true,
		},
		{
			name:    "no version to check",
			wantErr: "no version to check",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := newTestSpec(server.URL)
			for k, v := range tt.spec {
				spec[k] = v
			}

			e, err := New(spec)
			require.NoError(t, err)

			pass, message, err := e.Condition(context.Background(), tt.source, nil, pathresolver.Resolver{})
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantPass, pass, message)
		})
	}
}
