package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateEndpointDelimiters(t *testing.T) {
	for _, suffix := range []string{"?", "#", "?query", "#fragment"} {
		if err := ValidateEndpoint("https://example.test/api" + suffix); err == nil {
			t.Errorf("accepted endpoint with delimiter %q", suffix)
		}
	}
	if err := ValidateEndpoint("https://example.test/api%3F%23"); err != nil {
		t.Errorf("encoded path characters are valid: %v", err)
	}
}

// rewriteTransport sends every request to the test server, keeping the requested host
// so the handler can check which domain was asked.
type rewriteTransport struct {
	target string
	next   http.RoundTripper
}

func (r rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "https"
	clone.URL.Host = r.target
	clone.Host = req.URL.Host
	return r.next.RoundTrip(clone)
}

// TestAccountDIDResolvesHandleItself checks that a handle resolves through its own
// domain, never through a third-party resolution service.
func TestAccountDIDResolvesHandleItself(t *testing.T) {
	var requests []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Host+r.URL.Path)
		if r.Host == "bot.updatecli.test" && r.URL.Path == "/.well-known/atproto-did" {
			fmt.Fprint(w, "did:plc:bot\n")
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	c := New(RepoSpec{})
	c.skipDNSSuffixes = []string{".test"}
	c.HTTP.Transport = rewriteTransport{target: srv.Listener.Addr().String(), next: srv.Client().Transport}

	did, err := c.AccountDID(t.Context(), "bot.updatecli.test")
	require.NoError(t, err)
	assert.Equal(t, "did:plc:bot", did)
	assert.Equal(t, []string{"bot.updatecli.test/.well-known/atproto-did"}, requests)

	requests = nil
	_, err = c.AccountDID(t.Context(), "missing.updatecli.test")
	require.Error(t, err)

	requests = nil
	did, err = c.AccountDID(t.Context(), "did:plc:direct")
	require.NoError(t, err)
	assert.Equal(t, "did:plc:direct", did)
	assert.Empty(t, requests)
}
