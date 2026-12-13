package eksaddon

import (
	"context"
	"net/http"
	"net/http/httptest"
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
