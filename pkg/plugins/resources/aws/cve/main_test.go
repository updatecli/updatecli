package cve

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Fixtures retain the ID and package rows from the public ALAS records.
func fixtureServer(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.FileServer(http.Dir("testdata")))
	t.Cleanup(server.Close)
	return server.URL
}

func TestNew(t *testing.T) {
	c, err := New(map[string]any{"product": "AL2023"})
	require.NoError(t, err)
	require.Equal(t, "status", c.Spec.Output)
	require.Equal(t, fixed, c.Spec.Status)
	for _, spec := range []map[string]any{
		{}, {"product": "AL1"}, {"product": "AL2", "cve": "../CVE-2022-0847"},
		{"product": "AL2023", "repository": "kernel-5.4"},
		{"product": "AL2", "packages": []string{"kernel", "kernel"}},
		{"product": "AL2", "packages": []string{""}},
		{"product": "AL2", "package": "kernel"},
		{"product": "AL2", "url": "file:///tmp"},
		{"product": "AL2", "status": "unknown"},
		{"product": "AL2", "output": "version"},
	} {
		_, err := New(spec)
		require.Error(t, err, "%v", spec)
	}
}

func TestInvalidResponses(t *testing.T) {
	for _, body := range []string{
		`{`, `{"cve_id":"CVE-2022-0848"}`, `{"cve_id":"CVE-2022-0847","affected_packages":[]}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		t.Cleanup(server.Close)
		c, err := New(Spec{Product: "AL2", URL: server.URL})
		require.NoError(t, err)
		pass, _, err := c.Condition(t.Context(), "CVE-2022-0847", nil, pathresolver.Resolver{})
		require.Error(t, err)
		require.False(t, pass)
	}
}
