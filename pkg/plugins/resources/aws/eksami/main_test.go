package eksami

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
)

const parameterPrefix = "/aws/service/eks/optimized-ami/"

// newFakeSSM replays GetParametersByPath and GetParameter responses recorded from the
// real SSM API in us-east-1. Each testdata file holds every page of one listing, served
// back in pages of 10 parameters, the API maximum.
func newFakeSSM(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "unexpected method "+r.Method, http.StatusBadRequest)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "request isn't SigV4 signed", http.StatusForbidden)
			return
		}

		var input struct {
			Name      string
			Path      string
			Recursive bool
			NextToken string
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		var resp map[string]any
		switch r.Header.Get("X-Amz-Target") {
		case "AmazonSSM.GetParameter":
			parameters, err := loadParameters(path.Dir(input.Name))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			for _, p := range parameters {
				var param struct{ Name string }
				if err := json.Unmarshal(p, &param); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				if param.Name == input.Name {
					resp = map[string]any{"Parameter": p}
					break
				}
			}
			if resp == nil {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"__type":"ParameterNotFound"}`))
				return
			}
		case "AmazonSSM.GetParametersByPath":
			if input.Recursive {
				http.Error(w, "unexpected recursive listing", http.StatusBadRequest)
				return
			}
			parameters, err := loadParameters(input.Path)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			start := 0
			if input.NextToken != "" {
				start, _ = strconv.Atoi(input.NextToken)
			}
			end := min(start+10, len(parameters))
			resp = map[string]any{"Parameters": parameters[start:end]}
			if end < len(parameters) {
				resp["NextToken"] = strconv.Itoa(end)
			}
		default:
			http.Error(w, "unexpected target "+r.Header.Get("X-Amz-Target"), http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(server.Close)

	return server
}

// loadParameters returns the recorded parameters under an SSM path, none if it has no fixture.
func loadParameters(ssmPath string) ([]json.RawMessage, error) {
	// /aws/service/eks/optimized-ami/1.35/amazon-linux-2023/arm64/standard -> 1.35-arm64-standard
	parts := strings.Split(strings.TrimPrefix(ssmPath, parameterPrefix), "/")
	if len(parts) != 4 || parts[1] != "amazon-linux-2023" {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join("testdata", fmt.Sprintf("%s-%s-%s.json", parts[0], parts[2], parts[3])))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var listing struct{ Parameters []json.RawMessage }
	err = json.Unmarshal(data, &listing)
	return listing.Parameters, err
}

// newTestSpec returns a spec pointing at endpoint with fake static credentials, so requests are signed.
func newTestSpec(endpoint string, overrides map[string]any) map[string]any {
	spec := map[string]any{
		"endpoint":          endpoint,
		"accesskey":         "AKIAFAKEFAKEFAKEFAKE",
		"secretkey":         "fake-secret",
		"kubernetesversion": "1.35",
	}
	maps.Copy(spec, overrides)
	return spec
}

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		spec    map[string]any
		wantErr string
		want    Spec
	}{
		{
			name: "defaults",
			spec: map[string]any{"kubernetesversion": "1.35"},
			want: Spec{KubernetesVersion: "1.35", Architecture: "x86_64", Variant: "standard", Output: "imageid"},
		},
		{
			name: "fields are decoded",
			spec: map[string]any{"kubernetesversion": "1.34", "region": "eu-west-1", "architecture": "arm64", "variant": "nvidia", "output": "releaseversion"},
			want: Spec{Spec: client.Spec{Region: "eu-west-1"}, KubernetesVersion: "1.34", Architecture: "arm64", Variant: "nvidia", Output: "releaseversion"},
		},
		{
			name:    "kubernetesversion is required",
			spec:    map[string]any{},
			wantErr: `"kubernetesversion" is required`,
		},
		{
			name:    "kubernetesversion escaping the SSM path",
			spec:    map[string]any{"kubernetesversion": "../../../../../../myapp"},
			wantErr: `invalid kubernetesversion "../../../../../../myapp"`,
		},
		{
			name:    "kubernetesversion with extra path segments",
			spec:    map[string]any{"kubernetesversion": "1.35/../.."},
			wantErr: `invalid kubernetesversion "1.35/../.."`,
		},
		{
			name:    "kubernetesversion with a prefix",
			spec:    map[string]any{"kubernetesversion": "v1.35"},
			wantErr: `invalid kubernetesversion "v1.35"`,
		},
		{
			name:    "invalid architecture",
			spec:    map[string]any{"kubernetesversion": "1.35", "architecture": "amd64"},
			wantErr: `invalid architecture "amd64"`,
		},
		{
			name:    "invalid variant",
			spec:    map[string]any{"kubernetesversion": "1.35", "variant": "gpu"},
			wantErr: `invalid variant "gpu"`,
		},
		{
			name:    "invalid output",
			spec:    map[string]any{"kubernetesversion": "1.35", "output": "ami"},
			wantErr: `invalid output "ami"`,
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
			assert.Equal(t, tt.want, got.Spec)
		})
	}
}

func TestReportConfigOmitsCredentials(t *testing.T) {
	got, err := New(map[string]any{"region": "eu-west-1", "accesskey": "AK", "secretkey": "SK", "kubernetesversion": "1.35"})
	require.NoError(t, err)

	report := got.ReportConfig().(Spec)
	assert.Empty(t, report.AccessKey)
	assert.Empty(t, report.SecretKey)
	assert.Equal(t, "eu-west-1", report.Region)
	assert.Equal(t, "1.35", report.KubernetesVersion)
}
