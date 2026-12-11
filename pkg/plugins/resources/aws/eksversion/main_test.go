package eksversion

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// newFakeEKS replays DescribeClusterVersions responses recorded from the real
// EKS API in testdata. The unfiltered listing is split into two pages.
func newFakeEKS(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/cluster-versions" {
			http.Error(w, "unexpected request "+r.Method+" "+r.URL.Path, http.StatusBadRequest)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "request isn't SigV4 signed", http.StatusForbidden)
			return
		}

		q := r.URL.Query()
		exclusive := 0
		for _, param := range []string{"defaultOnly", "clusterVersions", "includeAll", "versionStatus"} {
			if q.Has(param) {
				exclusive++
			}
		}
		if exclusive > 1 {
			// Recorded from EKS when combining these parameters.
			w.Header().Set("x-amzn-ErrorType", "InvalidParameterException")
			http.Error(w, `{"message":"Only one of the defaultOnly, clusterVersions, includeAll or status request parameters is accepted at a time."}`, http.StatusBadRequest)
			return
		}

		var fixture string
		page := ""
		switch {
		case q.Get("defaultOnly") == "true":
			fixture = "default-only"
			q.Del("defaultOnly")
		case q.Get("versionStatus") == "STANDARD_SUPPORT":
			fixture = "standard-support"
			q.Del("versionStatus")
		case q.Get("versionStatus") == "UNSUPPORTED":
			fixture = "unsupported"
			q.Del("versionStatus")
		default:
			fixture = "all"
			page = q.Get("nextToken")
			q.Del("nextToken")
		}
		if len(q) > 0 {
			http.Error(w, "unexpected query "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}

		data, err := os.ReadFile(filepath.Join("testdata", fixture+".json"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}

		if fixture == "all" {
			var listing map[string][]json.RawMessage
			if err := json.Unmarshal(data, &listing); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			versions := listing["clusterVersions"]
			half := len(versions) / 2
			resp := map[string]any{"clusterVersions": versions[:half], "nextToken": "page2"}
			if page == "page2" {
				resp = map[string]any{"clusterVersions": versions[half:]}
			}
			data, _ = json.Marshal(resp)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)

	return server
}

// newTestSpec returns a spec pointing at endpoint with fake static credentials, so requests are signed.
func newTestSpec(endpoint string, overrides map[string]any) map[string]any {
	spec := map[string]any{
		"endpoint":  endpoint,
		"accesskey": "AKIAFAKEFAKEFAKEFAKE",
		"secretkey": "fake-secret",
	}
	maps.Copy(spec, overrides)
	return spec
}

func TestNew(t *testing.T) {
	tests := []struct {
		name          string
		spec          map[string]any
		wantErr       string
		wantStatus    types.VersionStatus
		wantFilter    version.Filter
		wantRegion    string
		wantAccessKey string
	}{
		{
			name:       "defaults",
			spec:       map[string]any{},
			wantFilter: version.Filter{Kind: "semver", Pattern: "*"},
			wantRegion: "us-east-1",
		},
		{
			name:          "status is case insensitive and client fields are decoded",
			spec:          map[string]any{"status": "Extended", "region": "eu-west-1", "accesskey": "AK", "secretkey": "SK"},
			wantStatus:    types.VersionStatusExtendedSupport,
			wantFilter:    version.Filter{Kind: "semver", Pattern: "*"},
			wantRegion:    "eu-west-1",
			wantAccessKey: "AK",
		},
		{
			name:    "invalid status",
			spec:    map[string]any{"status": "lts"},
			wantErr: `invalid status "lts"`,
		},
		{
			name:    "status and defaultonly are mutually exclusive",
			spec:    map[string]any{"status": "standard", "defaultonly": true},
			wantErr: `"status" and "defaultonly" can't be used together`,
		},
		{
			name:    "invalid version filter",
			spec:    map[string]any{"versionfilter": map[string]any{"kind": "nope"}},
			wantErr: "versionfilter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(tt.spec)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, got.Spec.versionStatus())
			assert.Equal(t, tt.wantFilter, got.versionFilter)
			assert.Equal(t, tt.wantRegion, got.Spec.Region)
			assert.Equal(t, tt.wantAccessKey, got.Spec.AccessKey)
		})
	}
}

func TestReportConfigOmitsCredentials(t *testing.T) {
	got, err := New(map[string]any{"region": "eu-west-1", "accesskey": "AK", "secretkey": "SK", "status": "standard"})
	require.NoError(t, err)

	report := got.ReportConfig().(Spec)
	assert.Empty(t, report.AccessKey)
	assert.Empty(t, report.SecretKey)
	assert.Equal(t, "eu-west-1", report.Region)
	assert.Equal(t, "standard", report.Status)
}
