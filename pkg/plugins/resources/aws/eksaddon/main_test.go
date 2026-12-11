package eksaddon

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// newFakeEKS replays DescribeAddonVersions responses recorded from the real EKS API
// in testdata. vpc-cni.json is trimmed to the newest versions, and the listing for
// Kubernetes 1.35 is split into two pages.
func newFakeEKS(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/addons/supported-versions" {
			http.Error(w, "unexpected request "+r.Method+" "+r.URL.Path, http.StatusBadRequest)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "request isn't SigV4 signed", http.StatusForbidden)
			return
		}

		q := r.URL.Query()
		addon := q.Get("addonName")
		kubernetesVersion := q.Get("kubernetesVersion")
		page := q.Get("nextToken")
		for _, param := range []string{"addonName", "kubernetesVersion", "nextToken"} {
			q.Del(param)
		}
		if len(q) > 0 {
			http.Error(w, "unexpected query "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}

		var fixture string
		switch {
		case addon == "vpc-cni" && kubernetesVersion == "1.35":
			fixture = "vpc-cni-1.35"
		case addon == "vpc-cni" && kubernetesVersion == "":
			fixture = "vpc-cni"
		default:
			fixture = "unknown"
		}

		data, err := os.ReadFile(filepath.Join("testdata", fixture+".json"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}

		if fixture == "vpc-cni-1.35" {
			var listing struct {
				Addons []map[string]json.RawMessage `json:"addons"`
			}
			if err := json.Unmarshal(data, &listing); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var versions []json.RawMessage
			if err := json.Unmarshal(listing.Addons[0]["addonVersions"], &versions); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			half := len(versions) / 2
			pageVersions, next := versions[:half], "page2"
			if page == "page2" {
				pageVersions, next = versions[half:], ""
			}
			listing.Addons[0]["addonVersions"], _ = json.Marshal(pageVersions)
			resp := map[string]any{"addons": listing.Addons}
			if next != "" {
				resp["nextToken"] = next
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
		"addon":     "vpc-cni",
	}
	maps.Copy(spec, overrides)
	return spec
}

func TestNew(t *testing.T) {
	tests := []struct {
		name          string
		spec          map[string]any
		wantErr       string
		wantFilter    version.Filter
		wantRegion    string
		wantAccessKey string
	}{
		{
			name:       "defaults",
			spec:       map[string]any{"addon": "vpc-cni"},
			wantFilter: version.Filter{Kind: "semver", Pattern: ">=0.0.0-0"},
			wantRegion: "us-east-1",
		},
		{
			name:          "client fields are decoded",
			spec:          map[string]any{"addon": "coredns", "region": "eu-west-1", "accesskey": "AK", "secretkey": "SK"},
			wantFilter:    version.Filter{Kind: "semver", Pattern: ">=0.0.0-0"},
			wantRegion:    "eu-west-1",
			wantAccessKey: "AK",
		},
		{
			name:       "custom version filter is kept",
			spec:       map[string]any{"addon": "vpc-cni", "versionfilter": map[string]any{"kind": "regex", "pattern": `^v1\.22\.`}},
			wantFilter: version.Filter{Kind: "regex", Pattern: `^v1\.22\.`},
			wantRegion: "us-east-1",
		},
		{
			name:    "addon is required",
			spec:    map[string]any{},
			wantErr: `"addon" is required`,
		},
		{
			name:    "defaultonly requires kubernetesversion",
			spec:    map[string]any{"addon": "vpc-cni", "defaultonly": true},
			wantErr: `"defaultonly" requires "kubernetesversion"`,
		},
		{
			name:    "invalid version filter",
			spec:    map[string]any{"addon": "vpc-cni", "versionfilter": map[string]any{"kind": "nope"}},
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
			assert.Equal(t, tt.wantFilter, got.versionFilter)
			assert.Equal(t, tt.wantRegion, got.Spec.Region)
			assert.Equal(t, tt.wantAccessKey, got.Spec.AccessKey)
		})
	}
}

func TestReportConfigOmitsCredentials(t *testing.T) {
	got, err := New(map[string]any{"region": "eu-west-1", "accesskey": "AK", "secretkey": "SK", "addon": "vpc-cni", "kubernetesversion": "1.35"})
	require.NoError(t, err)

	report := got.ReportConfig().(Spec)
	assert.Empty(t, report.AccessKey)
	assert.Empty(t, report.SecretKey)
	assert.Equal(t, "eu-west-1", report.Region)
	assert.Equal(t, "vpc-cni", report.Addon)
	assert.Equal(t, "1.35", report.KubernetesVersion)
}
