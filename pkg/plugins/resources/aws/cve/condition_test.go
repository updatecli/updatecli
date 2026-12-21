package cve

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestCondition(t *testing.T) {
	server := fixtureServer(t)
	const id = "CVE-2026-145930"
	for _, tt := range []struct {
		name    string
		spec    Spec
		pass    bool
		failure string
	}{
		{"all kernels pending", Spec{Product: "AL2023", Packages: []string{"kernel", "kernel6.12", "kernel6.18"}}, false, ""},
		{"source CVE", Spec{Product: "AL2023", Status: pending}, true, ""},
		{"explicit CVE overrides source", Spec{Product: "AL2023", CVE: "CVE-2022-0847"}, true, ""},
		{"core only", Spec{Product: "AL2", Repository: "core", Status: unaffected}, true, ""},
		{"unaffected is not fixed", Spec{Product: "AL2", Repository: "core"}, false, ""},
		{"include extras", Spec{Product: "AL2", Packages: []string{"kernel"}, Status: unaffected}, false, ""},
		{"extra only", Spec{Product: "AL2", Repository: "kernel-5.10", Status: pending}, true, ""},
		{"missing repository", Spec{Product: "AL2", Repository: "kernel-unknown"}, false, "no matching"},
		{"missing package", Spec{Product: "AL2023", CVE: "CVE-2022-0847", Packages: []string{"kernel", "missing"}}, false, "missing"},
		{"missing CVE", Spec{Product: "AL2", CVE: "CVE-2000-0000"}, false, "404"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.spec.URL = server
			c, err := New(tt.spec)
			require.NoError(t, err)
			pass, msg, err := c.Condition(t.Context(), id, nil, pathresolver.Resolver{})
			require.Equal(t, tt.pass, pass)
			if tt.failure != "" {
				require.ErrorContains(t, err, tt.failure)
				return
			}
			require.NoError(t, err)
			require.Contains(t, msg, "kernel")
		})
	}
}
