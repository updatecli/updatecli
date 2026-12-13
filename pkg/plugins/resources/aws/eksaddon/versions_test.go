package eksaddon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersionsStopsOnDuplicateToken(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"addons":[{"addonName":"vpc-cni","addonVersions":[{"addonVersion":"v1.0.0-eksbuild.1"}]}],"nextToken":"same"}`))
	}))
	t.Cleanup(server.Close)

	e, err := New(newTestSpec(server.URL, nil))
	require.NoError(t, err)

	// Without the duplicate token guard this would loop until the deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	versions, err := e.versions(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"v1.0.0-eksbuild.1", "v1.0.0-eksbuild.1"}, versions)
	assert.Equal(t, int32(2), requests.Load())
}

func TestCompareVersionsIsATotalOrder(t *testing.T) {
	want := []string{"latest", "zeta", "v1.9.0", "v1.10.0-eksbuild.1", "v1.10.0-eksbuild.2", "v1.10.0"}

	// Every input order must give the same result, the latest semver version last.
	inputs := [][]string{
		{"v1.10.0", "zeta", "v1.9.0", "latest", "v1.10.0-eksbuild.2", "v1.10.0-eksbuild.1"},
		{"latest", "v1.10.0-eksbuild.1", "v1.10.0", "v1.9.0", "zeta", "v1.10.0-eksbuild.2"},
		{"v1.9.0", "v1.10.0-eksbuild.2", "latest", "zeta", "v1.10.0-eksbuild.1", "v1.10.0"},
	}
	for _, in := range inputs {
		got := slices.Clone(in)
		slices.SortStableFunc(got, compareVersions)
		assert.Equal(t, want, got, "input %v", in)
	}
}
