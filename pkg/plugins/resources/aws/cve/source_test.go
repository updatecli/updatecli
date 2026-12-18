package cve

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestSource(t *testing.T) {
	server := fixtureServer(t)
	for _, tt := range []struct {
		id, output, want, failure string
	}{
		{"CVE-2026-145930", "status", "pending", ""},
		{"CVE-2023-45853", "status", "fixed", ""},
		{"CVE-2022-0847", "advisory", "ALAS2023-2023-070", ""},
		{"CVE-2022-0847", "advisoryurl", "https://alas.aws.amazon.com/AL2023/ALAS2023-2023-070.html", ""},
		{"CVE-2026-134056", "releasedate", "2026-12-17", ""},
		{"CVE-2026-134056", "advisory", "", "expected one advisory"},
		{"CVE-2026-145930", "releasedate", "", "pending"},
		{"", "status", "", "expected a CVE"},
	} {
		t.Run(tt.id+"/"+tt.output, func(t *testing.T) {
			c, err := New(map[string]any{"product": "AL2023", "cve": tt.id, "url": server, "output": tt.output})
			require.NoError(t, err)
			var res result.Source
			err = c.Source(t.Context(), pathresolver.Resolver{}, &res)
			if tt.failure != "" {
				require.ErrorContains(t, err, tt.failure)
				return
			}
			require.NoError(t, err)
			require.Equal(t, result.SUCCESS, res.Result)
			require.Equal(t, tt.want, res.Information)
		})
	}
}
