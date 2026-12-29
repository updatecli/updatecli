package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	stdlog "log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	ggcrregistry "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/registry"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/docker"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

const (
	testChangelog = `# Changelog

## 0.5.0

* Add merge strategy

## 0.4.0

* Add labels

## 0.3.3

* Fix template
`
)

// rawManifest is a manifest pushed as is to the test registry.
type rawManifest struct {
	body []byte
}

func (m rawManifest) RawManifest() ([]byte, error) { return m.body, nil }

func (m rawManifest) MediaType() (types.MediaType, error) { return types.OCIManifestSchema1, nil }

// testRegistry is an in-memory registry, requiring basic authentication when username is set.
type testRegistry struct {
	host    string
	options []remote.Option
}

func newTestRegistry(t *testing.T, username, password string) *testRegistry {
	t.Helper()

	handler := ggcrregistry.New(ggcrregistry.Logger(stdlog.New(io.Discard, "", 0)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if username != "" {
			u, p, ok := r.BasicAuth()
			if !ok || u != username || p != password {
				w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	require.NoError(t, err)

	reg := &testRegistry{host: u.Host}
	if username != "" {
		reg.options = append(reg.options, remote.WithAuth(&authn.Basic{Username: username, Password: password}))
	}

	return reg
}

// push publishes a policy version with annotations and returns its digest. A legacy policy
// holds its artifact type in the config media type, as OCI 1.0 manifests do.
func (r *testRegistry) push(t *testing.T, policy, version, artifactType string, legacy bool, annotations map[string]string) string {
	t.Helper()

	m := map[string]any{
		"schemaVersion": 2,
		"mediaType":     string(types.OCIManifestSchema1),
		"config": map[string]any{
			"mediaType": "application/vnd.oci.empty.v1+json",
			"digest":    "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
			"size":      2,
		},
		"layers":      []any{},
		"annotations": annotations,
	}
	if legacy {
		m["config"].(map[string]any)["mediaType"] = artifactType
	} else {
		m["artifactType"] = artifactType
	}

	body, err := json.Marshal(m)
	require.NoError(t, err)

	ref, err := name.ParseReference(r.host + "/" + policy + ":" + version)
	require.NoError(t, err)
	require.NoError(t, remote.Put(ref, rawManifest{body: body}, r.options...))

	digest, _, err := v1.SHA256(bytes.NewReader(body))
	require.NoError(t, err)

	return digest.String()
}

// newChangelogServer serves testChangelog at /CHANGELOG.md.
func newChangelogServer(t *testing.T) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/CHANGELOG.md" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(testChangelog))
	}))
	t.Cleanup(server.Close)

	return server.URL + "/CHANGELOG.md"
}

func TestValidate(t *testing.T) {
	testdata := []struct {
		policy  string
		wantErr bool
	}{
		{policy: "ghcr.io/updatecli/policies/autodiscovery/golang"},
		{policy: "localhost:5000/policies/golang"},
		{policy: "mypolicy"},
		{policy: "", wantErr: true},
		{policy: "ghcr.io/updatecli/policies/autodiscovery/golang:0.15.0", wantErr: true},
		{policy: "ghcr.io/updatecli/policies/autodiscovery/golang@sha256:abc", wantErr: true},
		{policy: "ghcr.io/Updatecli/Policies", wantErr: true},
	}

	for _, tt := range testdata {
		_, err := New(Spec{Spec: oci.Spec{Name: tt.policy}})
		if tt.wantErr {
			assert.Error(t, err, tt.policy)
			continue
		}
		assert.NoError(t, err, tt.policy)
	}

	_, err := New(Spec{Spec: oci.Spec{Name: "ghcr.io/updatecli/policies/file", InlineKeyChain: docker.InlineKeyChain{Username: "user"}}})
	assert.Error(t, err, "username without password")
}

func TestNewFromManifest(t *testing.T) {
	p, err := New(map[string]interface{}{
		"name":     "ghcr.io/updatecli/policies/autodiscovery/golang",
		"version":  "0.15.0",
		"digest":   true,
		"username": "user",
		"password": "secret",
	})
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/updatecli/policies/autodiscovery/golang", p.spec.Name)
	assert.Equal(t, "0.15.0", p.spec.Version)
	assert.True(t, p.spec.Digest)
	assert.Equal(t, "user", p.spec.Username)
	assert.Equal(t, Spec{Spec: oci.Spec{Name: p.spec.Name, Version: "0.15.0", Digest: true}}, p.ReportConfig())
}

func TestSource(t *testing.T) {
	reg := newTestRegistry(t, "", "")
	reg.push(t, "policy", "0.4.0", registry.PolicyArtifactType, false, nil)
	digest := reg.push(t, "policy", "0.5.0", registry.PolicyArtifactType, false, nil)
	reg.push(t, "policy", "1.0.0-rc.1", registry.PolicyArtifactType, false, nil)
	legacyDigest := reg.push(t, "legacy", "0.2.0", registry.PolicyArtifactType, true, nil)
	reg.push(t, "image", "1.0.0", "application/vnd.oci.image.config.v1+json", true, nil)

	testdata := []struct {
		name     string
		spec     Spec
		expected string
		wantErr  bool
	}{
		{name: "latest semver version", spec: Spec{Spec: oci.Spec{Name: reg.host + "/policy"}}, expected: "0.5.0"},
		{name: "with digest", spec: Spec{Spec: oci.Spec{Name: reg.host + "/policy", Digest: true}}, expected: "0.5.0@" + digest},
		{name: "OCI 1.0 policy", spec: Spec{Spec: oci.Spec{Name: reg.host + "/legacy", Digest: true}}, expected: "0.2.0@" + legacyDigest},
		{name: "pinned version", spec: Spec{Spec: oci.Spec{Name: reg.host + "/policy", Version: "0.4.0"}}, expected: "0.4.0"},
		{name: "pinned version with digest", spec: Spec{Spec: oci.Spec{Name: reg.host + "/policy", Version: "0.5.0", Digest: true}}, expected: "0.5.0@" + digest},
		{name: "missing pinned version", spec: Spec{Spec: oci.Spec{Name: reg.host + "/policy", Version: "9.9.9"}}, wantErr: true},
		{name: "not a policy", spec: Spec{Spec: oci.Spec{Name: reg.host + "/image"}}, wantErr: true},
		{name: "missing policy", spec: Spec{Spec: oci.Spec{Name: reg.host + "/missing"}}, wantErr: true},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			p, err := New(tt.spec)
			require.NoError(t, err)

			got := result.Source{}
			err = p.Source(context.Background(), pathresolver.Resolver{}, &got)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, result.SUCCESS, got.Result)
			assert.Equal(t, tt.expected, got.Information)
		})
	}
}

func TestSourceWithCredentials(t *testing.T) {
	reg := newTestRegistry(t, "user", "secret")
	reg.push(t, "policy", "0.5.0", registry.PolicyArtifactType, false, nil)

	anonymous, err := New(Spec{Spec: oci.Spec{Name: reg.host + "/policy"}})
	require.NoError(t, err)
	assert.Error(t, anonymous.Source(context.Background(), pathresolver.Resolver{}, &result.Source{}))

	authenticated, err := New(Spec{Spec: oci.Spec{
		Name:           reg.host + "/policy",
		InlineKeyChain: docker.InlineKeyChain{Username: "user", Password: "secret"},
	}})
	require.NoError(t, err)

	got := result.Source{}
	require.NoError(t, authenticated.Source(context.Background(), pathresolver.Resolver{}, &got))
	assert.Equal(t, "0.5.0", got.Information)
}

func TestCondition(t *testing.T) {
	reg := newTestRegistry(t, "", "")
	digest := reg.push(t, "policy", "0.5.0", registry.PolicyArtifactType, false, nil)
	reg.push(t, "image", "1.0.0", "application/vnd.oci.image.config.v1+json", true, nil)

	otherDigest := "sha256:0000000000000000000000000000000000000000000000000000000000000000"

	testdata := []struct {
		name     string
		policy   string
		version  string
		source   string
		expected bool
		wantErr  bool
	}{
		{name: "version from the source", policy: "policy", source: "0.5.0", expected: true},
		{name: "version from the spec", policy: "policy", version: "0.5.0", source: "9.9.9", expected: true},
		{name: "matching digest", policy: "policy", source: "0.5.0@" + digest, expected: true},
		{name: "different digest", policy: "policy", source: "0.5.0@" + otherDigest},
		{name: "missing version", policy: "policy", source: "9.9.9"},
		{name: "not a policy", policy: "image", source: "1.0.0", wantErr: true},
		{name: "no version", policy: "policy", source: "@" + digest, wantErr: true},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			p, err := New(Spec{Spec: oci.Spec{Name: reg.host + "/" + tt.policy, Version: tt.version}})
			require.NoError(t, err)

			got, _, err := p.Condition(context.Background(), tt.source, nil, pathresolver.Resolver{})
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestTargetNotSupported(t *testing.T) {
	p, err := New(Spec{Spec: oci.Spec{Name: "ghcr.io/updatecli/policies/file"}})
	require.NoError(t, err)
	assert.Error(t, p.Target(context.Background(), "", nil, pathresolver.Resolver{}, true, &result.Target{}))
}

func TestPurl(t *testing.T) {
	p, err := New(Spec{Spec: oci.Spec{Name: "ghcr.io/updatecli/policies/autodiscovery/golang"}})
	require.NoError(t, err)

	got, err := p.Purl()
	require.NoError(t, err)
	assert.Equal(t, "pkg:oci/golang?repository_url=ghcr.io%2Fupdatecli%2Fpolicies%2Fautodiscovery%2Fgolang", got)
}
