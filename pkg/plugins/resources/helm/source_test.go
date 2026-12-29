package helm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	helmregistry "helm.sh/helm/v3/pkg/registry"
)

// TestSource is an integration tests that test that retrieving source value effectively works
func TestSource(t *testing.T) {

	tests := []struct {
		name                 string
		chart                Spec
		expected             string
		expectedError        bool
		expectedErrorMessage error
	}{
		{
			name: "Successful result",
			chart: Spec{
				URL:  "https://stenic.github.io/helm-charts",
				Name: "proxy",
			},
			expected: "1.0.3",
		},
		{
			name: "Chart not found",
			chart: Spec{
				URL:  "https://charts.jetstack.io",
				Name: "tor-prox",
			},
			expectedError:        true,
			expectedErrorMessage: errors.New("helm chart \"tor-prox\" not found from Helm Chart repository \"https://example.com/index.yaml\""),
		},
		{
			name: "Registry not found",
			chart: Spec{
				URL:     "https://example.com",
				Name:    "jenkins",
				Version: "999",
			},
			expected:             "",
			expectedError:        true,
			expectedErrorMessage: errors.New("something went wrong while contacting \"https://example.com/index.yaml\""),
		},
		// Disabling the test for now as the GitHub Action doesn't have credentials nor allowed to anonymously query the ghcr.io API
		//{
		//	name: "Successful OCI result",
		//	chart: Spec{
		//		URL:  "oci://ghcr.io/olblak/charts/",
		//		Name: "upgrade-responder",
		//		VersionFilter: version.Filter{
		//			Kind:    "semver",
		//			Pattern: "v0.1.5",
		//		},
		//	},
		//	expected: "v0.1.5",
		//},
		//{
		//	name: "Successful OCI result using semver version filter",
		//	chart: Spec{
		//		URL:  "oci://ghcr.io/olblak/charts",
		//		Name: "upgrade-responder",
		//		VersionFilter: version.Filter{
		//			Kind:    "semver",
		//			Pattern: "v0.1.5",
		//		},
		//	},
		//	expected: "v0.1.5",
		//},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(tt.chart)
			require.NoError(t, err)

			gotResult := result.Source{}
			err = got.Source(context.Background(), pathresolver.Resolver{}, &gotResult)

			switch tt.expectedError {
			case true:
				assert.Error(t, err)
			case false:
				require.NoError(t, err)
			}
			assert.Equal(t, tt.expected, gotResult.Information)
		})
	}
}

func TestSourceAge(t *testing.T) {
	// testdata/age holds 1.0.0 created long ago, 1.1.0 created in the future, so always
	// too recent for a minimum age, and 1.2.0 without a creation date.
	tests := []struct {
		name           string
		age            age.Spec
		filter         version.Filter
		expected       string
		expectedResult string
		expectedError  bool
	}{
		{
			name:           "no age filter keeps every version",
			expected:       "1.2.0",
			expectedResult: result.SUCCESS,
		},
		{
			name:           "minimum age skips recent and undated versions",
			age:            age.Spec{Minimum: "7d"},
			expected:       "1.0.0",
			expectedResult: result.SUCCESS,
		},
		{
			name:           "every matching version still cooling down",
			age:            age.Spec{Minimum: "7d"},
			filter:         version.Filter{Kind: "semver", Pattern: "~1.1"},
			expectedResult: result.SKIPPED,
		},
		{
			name:          "only an undated version matches while another passes the age filter",
			age:           age.Spec{Minimum: "7d"},
			filter:        version.Filter{Kind: "semver", Pattern: ">=1.2.0"},
			expectedError: true,
		},
		{
			name:           "only an undated version matches and no version passes the age filter",
			age:            age.Spec{Minimum: "36500d"},
			filter:         version.Filter{Kind: "semver", Pattern: ">=1.2.0"},
			expectedResult: result.SKIPPED,
		},
		{
			name:          "no version matching the filter at all",
			age:           age.Spec{Minimum: "7d"},
			filter:        version.Filter{Kind: "semver", Pattern: ">=2.0.0"},
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(Spec{
				URL:           "testdata/age",
				Name:          "app",
				Age:           tt.age,
				VersionFilter: tt.filter,
			})
			require.NoError(t, err)

			gotResult := result.Source{}
			err = got.Source(context.Background(), pathresolver.Resolver{}, &gotResult)
			if tt.expectedError {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedResult, gotResult.Result)
			assert.Equal(t, tt.expected, gotResult.Information)
		})
	}
}

func TestNewAge(t *testing.T) {
	_, err := New(Spec{URL: "oci://ghcr.io/example/charts", Name: "app", Age: age.Spec{Minimum: "7d"}})
	assert.ErrorIs(t, err, ErrWrongConfig)

	_, err = New(Spec{URL: "https://example.com", Name: "app", Age: age.Spec{Minimum: "seven days"}})
	assert.Error(t, err)

	_, err = New(Spec{URL: "https://example.com", Name: "app", Age: age.Spec{Minimum: "7d"}})
	assert.NoError(t, err)
}

/*
ociTestRepository is the repository of the test registry the artifacts are pushed to, as
"charts/app", so a source reading it is configured with the url "oci://<host>/charts" and
the name "app".
*/
const ociTestRepository = "charts/app"

/*
ociManifestFailure configures an error response returned by ociTestRegistry for manifest
requests of a tag. HEAD requests only write headers and the status code, while GET requests
also write body when non-empty.
*/
type ociManifestFailure struct {
	status      int
	contentType string
	body        string
}

/*
ociTestRegistry is an in-memory registry counting the manifest requests it serves, the HEAD
ones apart from the GET ones, so a source is proved to fetch the manifest of a tag only. The
manifest requests of a tag can be made to fail, or to answer a manifest that can't be read.
*/
type ociTestRegistry struct {
	host             string
	manifestRequests atomic.Int32
	headRequests     atomic.Int32
	// failures answers the manifest requests of a tag with a configured failure response, set after the artifacts are pushed
	failures map[string]ociManifestFailure
	// headFailures answers the HEAD manifest requests of a tag with a status code, set after the artifacts are pushed
	headFailures map[string]int
	// broken answers the manifest requests of a tag with a manifest that can't be read, set after the artifacts are pushed
	broken map[string]bool
}

func newOCITestRegistry(t *testing.T) *ociTestRegistry {
	t.Helper()

	reg := &ociTestRegistry{failures: map[string]ociManifestFailure{}, headFailures: map[string]int{}, broken: map[string]bool{}}
	handler := registry.New(registry.Logger(stdlog.New(io.Discard, "", 0)))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/manifests/") {
			_, tag, _ := strings.Cut(r.URL.Path, "/manifests/")

			switch r.Method {
			case http.MethodHead:
				reg.headRequests.Add(1)
				if code, found := reg.headFailures[tag]; found {
					w.WriteHeader(code)
					return
				}
				if failure, found := reg.failures[tag]; found {
					if failure.contentType != "" {
						w.Header().Set("Content-Type", failure.contentType)
					}
					w.WriteHeader(failure.status)
					return
				}

			case http.MethodGet:
				reg.manifestRequests.Add(1)
				if failure, found := reg.failures[tag]; found {
					if failure.contentType != "" {
						w.Header().Set("Content-Type", failure.contentType)
					}
					w.WriteHeader(failure.status)
					if failure.body != "" {
						_, _ = w.Write([]byte(failure.body))
					}
					return
				}
				if reg.broken[tag] {
					w.Header().Set("Content-Type", string(types.OCIManifestSchema1))
					_, _ = w.Write([]byte("not a manifest"))
					return
				}
			}
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	reg.host = u.Host

	return reg
}

// ociArtifact describes an artifact pushed to the test repository, by the kind of manifest
// holding it: an "image", an image "index", a "chart" as the Helm client pushes one, or a
// "legacy chart" holding the deprecated chart layer media type.
type ociArtifact struct {
	tag  string
	kind string
}

// push pushes the artifacts to the test repository, then resets the manifest request
// counters, so they only count the requests of the source.
func (reg *ociTestRegistry) push(t *testing.T, artifacts ...ociArtifact) {
	t.Helper()

	for _, artifact := range artifacts {
		ref, err := name.ParseReference(reg.host + "/" + ociTestRepository + ":" + artifact.tag)
		require.NoError(t, err)

		switch artifact.kind {
		case "image", "index":
			// A container image, whose manifest holds neither the config nor the layers of a chart
			img, err := random.Image(64, 1)
			require.NoError(t, err)

			if artifact.kind == "image" {
				require.NoError(t, remote.Write(ref, img))
				continue
			}

			index := mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: img})
			require.NoError(t, remote.WriteIndex(ref, index))

		case "chart", "legacy chart":
			var chartLayer types.MediaType = helmregistry.ChartLayerMediaType
			if artifact.kind == "legacy chart" {
				chartLayer = helmregistry.LegacyChartLayerMediaType
			}

			require.NoError(t, remote.Put(ref, newChartManifest(t, artifact.tag, chartLayer)))

		default:
			t.Fatalf("unknown artifact kind %q", artifact.kind)
		}
	}

	reg.manifestRequests.Store(0)
	reg.headRequests.Store(0)
}

/*
newChartManifest returns the manifest of an artifact holding a Helm chart, as the Helm
client pushes one, to be pushed to the test registry as is. The blobs it references aren't
pushed, as a source only reads the manifests.
*/
func newChartManifest(t *testing.T, chartVersion string, chartLayer types.MediaType) chartManifest {
	t.Helper()

	config, err := json.Marshal(map[string]string{
		"name":       "app",
		"version":    chartVersion,
		"apiVersion": "v2",
	})
	require.NoError(t, err)
	configDigest, configSize, err := v1.SHA256(bytes.NewReader(config))
	require.NoError(t, err)

	chart := []byte(fmt.Sprintf("the chart %s", chartVersion))
	chartDigest, chartSize, err := v1.SHA256(bytes.NewReader(chart))
	require.NoError(t, err)

	manifest, err := json.Marshal(v1.Manifest{
		SchemaVersion: 2,
		MediaType:     types.OCIManifestSchema1,
		Config: v1.Descriptor{
			MediaType: helmregistry.ConfigMediaType,
			Digest:    configDigest,
			Size:      configSize,
		},
		Layers: []v1.Descriptor{
			{
				MediaType: chartLayer,
				Digest:    chartDigest,
				Size:      chartSize,
			},
		},
	})
	require.NoError(t, err)

	return chartManifest{manifest: manifest, mediaType: types.OCIManifestSchema1}
}

// chartManifest is a manifest the tests push to a registry as is
type chartManifest struct {
	manifest  []byte
	mediaType types.MediaType
}

func (m chartManifest) RawManifest() ([]byte, error) {
	return m.manifest, nil
}

func (m chartManifest) MediaType() (types.MediaType, error) {
	return m.mediaType, nil
}

func TestOCISource(t *testing.T) {
	tests := []struct {
		name string
		// artifacts, pushed to the test repository before the source runs
		artifacts []ociArtifact
		// failures, headFailures and broken, set once the artifacts are pushed
		failures     map[string]ociManifestFailure
		headFailures map[string]int
		broken       []string
		filter       version.Filter
		// want is the version the source is expected to find
		want string
		// wantResult is the result the source is expected to report
		wantResult string
		// wantErr holds the messages the error of the source is expected to carry
		wantErr []string
		// wantRequests is the number of GET manifest requests the source is expected to make,
		// unchecked when 0
		wantRequests int32
		// wantHeadRequests is the number of HEAD manifest requests the source is expected to make,
		// unchecked when 0
		wantHeadRequests int32
	}{
		{
			name: "the wildcard filter selects the Helm chart, not the image tag winning it",
			artifacts: []ociArtifact{
				{tag: "20221219", kind: "image"},
				{tag: "1.6.0", kind: "chart"},
			},
			filter:     version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			want:       "1.6.0",
			wantResult: result.SUCCESS,
		},
		{
			name: "the wildcard filter selects the Helm chart, not the image index winning it",
			artifacts: []ociArtifact{
				{tag: "1.7.0", kind: "index"},
				{tag: "1.6.0", kind: "chart"},
			},
			filter:     version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			want:       "1.6.0",
			wantResult: result.SUCCESS,
		},
		{
			name: "a Helm chart holding the legacy chart layer media type is selected",
			artifacts: []ociArtifact{
				{tag: "1.6.0", kind: "legacy chart"},
			},
			filter:     version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			want:       "1.6.0",
			wantResult: result.SUCCESS,
		},
		{
			name: "the manifest of the winning tag alone is fetched",
			artifacts: []ociArtifact{
				{tag: "1.5.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			want:             "1.6.0",
			wantResult:       result.SUCCESS,
			wantRequests:     1,
			wantHeadRequests: 1,
		},
		{
			name: "every image tag winning the filter is rejected without fetching its manifest",
			artifacts: []ociArtifact{
				{tag: "2.2.0", kind: "image"},
				{tag: "2.1.0", kind: "index"},
				{tag: "2.0.0", kind: "image"},
				{tag: "1.6.0", kind: "chart"},
			},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			want:             "1.6.0",
			wantResult:       result.SUCCESS,
			wantRequests:     1,
			wantHeadRequests: 4,
		},
		{
			name: "a registry not answering HEAD requests is read with GET requests",
			artifacts: []ociArtifact{
				{tag: "2.0.0", kind: "image"},
				{tag: "1.6.0", kind: "chart"},
			},
			headFailures:     map[string]int{"2.0.0": http.StatusMethodNotAllowed, "1.6.0": http.StatusMethodNotAllowed},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			want:             "1.6.0",
			wantResult:       result.SUCCESS,
			wantRequests:     2,
			wantHeadRequests: 2,
		},
		{
			name: "a tag the registry doesn't know anymore is skipped",
			artifacts: []ociArtifact{
				{tag: "1.7.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			failures: map[string]ociManifestFailure{
				"1.7.0": {
					status:      http.StatusNotFound,
					contentType: "application/json",
					body:        `{"errors":[{"code":"MANIFEST_UNKNOWN","message":"manifest unknown"}]}`,
				},
			},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			want:             "1.6.0",
			wantResult:       result.SUCCESS,
			wantRequests:     2,
			wantHeadRequests: 2,
		},
		{
			name: "an empty 404 response for the tag winning the filter fails",
			artifacts: []ociArtifact{
				{tag: "1.7.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			failures: map[string]ociManifestFailure{
				"1.7.0": {status: http.StatusNotFound},
			},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr:          []string{"unable to get the manifest", "1.7.0", "404"},
			wantRequests:     1,
			wantHeadRequests: 1,
		},
		{
			name: "a malformed 404 response for the tag winning the filter fails",
			artifacts: []ociArtifact{
				{tag: "1.7.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			failures: map[string]ociManifestFailure{
				"1.7.0": {
					status:      http.StatusNotFound,
					contentType: "application/json",
					body:        `{"errors":[`,
				},
			},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr:          []string{"unable to get the manifest", "1.7.0", "404"},
			wantRequests:     1,
			wantHeadRequests: 1,
		},
		{
			name: "a plain-text upstream 404 response for the tag winning the filter fails",
			artifacts: []ociArtifact{
				{tag: "1.7.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			failures: map[string]ociManifestFailure{
				"1.7.0": {
					status:      http.StatusNotFound,
					contentType: "text/plain",
					body:        "404 page not found",
				},
			},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr:          []string{"unable to get the manifest", "1.7.0", "404 page not found"},
			wantRequests:     1,
			wantHeadRequests: 1,
		},
		{
			name: "a NAME_UNKNOWN 404 response for the tag winning the filter fails",
			artifacts: []ociArtifact{
				{tag: "1.7.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			failures: map[string]ociManifestFailure{
				"1.7.0": {
					status:      http.StatusNotFound,
					contentType: "application/json",
					body:        `{"errors":[{"code":"NAME_UNKNOWN","message":"repository name not known to registry"}]}`,
				},
			},
			filter:           version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr:          []string{"unable to get the manifest", "1.7.0", "NAME_UNKNOWN"},
			wantRequests:     1,
			wantHeadRequests: 1,
		},
		{
			name: "a registry refusing access to the tag winning the filter fails",
			artifacts: []ociArtifact{
				{tag: "1.7.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			failures: map[string]ociManifestFailure{
				"1.7.0": {status: http.StatusForbidden},
			},
			filter:  version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr: []string{"unable to get the manifest", "1.7.0"},
		},
		{
			name: "a repository holding no Helm chart fails",
			artifacts: []ociArtifact{
				{tag: "20221219", kind: "image"},
			},
			filter:  version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr: []string{"no OCI Helm chart version found", "20221219"},
		},
		{
			name: "a registry failing to answer for the tag winning the filter fails",
			artifacts: []ociArtifact{
				{tag: "20221219", kind: "image"},
				{tag: "1.6.0", kind: "chart"},
			},
			failures: map[string]ociManifestFailure{
				"20221219": {status: http.StatusInternalServerError},
			},
			filter:  version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr: []string{"unable to get the manifest", "20221219"},
		},
		{
			name: "a manifest that can't be read fails",
			artifacts: []ociArtifact{
				{tag: "1.5.0", kind: "chart"},
				{tag: "1.6.0", kind: "chart"},
			},
			broken:  []string{"1.6.0"},
			filter:  version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"},
			wantErr: []string{"unable to read the manifest", "1.6.0"},
		},
		{
			name: "a version filter matching no version fails",
			artifacts: []ociArtifact{
				{tag: "1.6.0", kind: "chart"},
			},
			filter:  version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: ">=2.0.0"},
			wantErr: []string{"filtering OCI helm chart version"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := newOCITestRegistry(t)
			reg.push(t, tt.artifacts...)

			reg.failures = tt.failures
			reg.headFailures = tt.headFailures
			for _, tag := range tt.broken {
				reg.broken[tag] = true
			}

			chart, err := New(Spec{
				URL:           "oci://" + reg.host + "/charts",
				Name:          "app",
				VersionFilter: tt.filter,
			})
			require.NoError(t, err)

			gotResult := result.Source{}
			err = chart.Source(context.Background(), pathresolver.Resolver{}, &gotResult)

			if len(tt.wantErr) > 0 {
				require.Error(t, err)
				for _, want := range tt.wantErr {
					assert.ErrorContains(t, err, want)
				}
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.want, gotResult.Information)
			assert.Equal(t, tt.wantResult, gotResult.Result)

			if tt.wantRequests > 0 {
				assert.Equal(t, tt.wantRequests, reg.manifestRequests.Load())
			}
			if tt.wantHeadRequests > 0 {
				assert.Equal(t, tt.wantHeadRequests, reg.headRequests.Load())
			}
		})
	}
}
