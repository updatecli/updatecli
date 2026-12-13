package eksversion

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
			name: "latest version across all pages",
			spec: map[string]any{},
			want: "1.37",
		},
		{
			name: "latest version in standard support",
			spec: map[string]any{"status": "standard"},
			want: "1.37",
		},
		{
			name: "default version",
			spec: map[string]any{"defaultonly": true},
			want: "1.37",
		},
		{
			name: "latest unsupported version",
			spec: map[string]any{"status": "unsupported"},
			want: "1.31",
		},
		{
			name: "version filter pins a minor range",
			spec: map[string]any{"versionfilter": map[string]any{"kind": "semver", "pattern": "<=1.33"}},
			want: "1.33",
		},
		{
			name: "version filter pattern without kind defaults to semver",
			spec: map[string]any{"versionfilter": map[string]any{"pattern": "<=1.33"}},
			want: "1.33",
		},
		{
			name: "latest version filter picks the newest version",
			spec: map[string]any{"versionfilter": map[string]any{"kind": "latest"}},
			want: "1.37",
		},
		{
			name: "regex version filter picks the newest match",
			spec: map[string]any{"versionfilter": map[string]any{"kind": "regex", "pattern": `^1\.\d+$`}},
			want: "1.37",
		},
		{
			name:    "no version matches the filter",
			spec:    map[string]any{"versionfilter": map[string]any{"kind": "semver", "pattern": "~2"}},
			wantErr: "no EKS version found",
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
