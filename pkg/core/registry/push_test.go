package registry

import (
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	ggcrregistry "github.com/google/go-containerregistry/pkg/registry"
	ggcrremote "github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPolicyAnnotations(t *testing.T) {
	created := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	got := policyAnnotations(&PolicySpec{
		Authors:   []string{"Alice", "Bob"},
		Licenses:  []string{"MIT", "Apache-2.0"},
		Changelog: "https://example.com/CHANGELOG.md",
		Version:   "0.5.0",
	}, created)

	assert.Equal(t, map[string]string{
		"org.opencontainers.image.created":  "2026-12-22T10:00:00Z",
		"org.opencontainers.image.authors":  "Alice, Bob",
		"org.opencontainers.image.licenses": "MIT AND Apache-2.0",
		"org.opencontainers.image.version":  "0.5.0",
		"io.updatecli.policy.changelog":     "https://example.com/CHANGELOG.md",
	}, got)

	assert.NotContains(t, policyAnnotations(&PolicySpec{Version: "0.5.0"}, created), PolicyChangelogAnnotation)
}

func TestCreatedTime(t *testing.T) {
	t.Setenv(sourceDateEpochEnv, "1766397600")
	got, err := createdTime()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 12, 22, 10, 0, 0, 0, time.UTC), got)

	t.Setenv(sourceDateEpochEnv, "yesterday")
	_, err = createdTime()
	assert.Error(t, err)

	t.Setenv(sourceDateEpochEnv, "")
	got, err = createdTime()
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), got, time.Minute)
}

func TestLicenseExpression(t *testing.T) {
	testdata := map[string][]string{
		"":                                     nil,
		"Apache-2.0":                           {"Apache-2.0"},
		"MIT OR Apache-2.0":                    {"MIT OR Apache-2.0"},
		"MIT AND Apache-2.0":                   {"MIT", " Apache-2.0 ", ""},
		"(MIT OR Apache-2.0) AND BSD-3-Clause": {"MIT OR Apache-2.0", "BSD-3-Clause"},
	}

	for expected, licenses := range testdata {
		assert.Equal(t, expected, licenseExpression(licenses), licenses)
	}
}

func TestPushEveryReference(t *testing.T) {
	t.Setenv("DOCKER_CONFIG", t.TempDir())

	server := httptest.NewServer(ggcrregistry.New(ggcrregistry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)
	host := strings.TrimPrefix(server.URL, "http://")

	policy, err := LoadPolicyFile("testdata/Policy.yaml")
	require.NoError(t, err)

	push := func(references ...string) error {
		return Push(PushData{
			PolicyReferenceNames: references,
			PolicyMetadataFile:   "testdata/Policy.yaml",
			ManifestsFiles:       []string{"testdata/venom.yaml"},
			DisableTLS:           true,
			FileStore:            ".",
		})
	}

	published := func(repository string) bool {
		ref, err := name.ParseReference(host+"/"+repository+":"+policy.Version, name.Insecure)
		require.NoError(t, err)
		_, err = ggcrremote.Head(ref)
		return err == nil
	}

	// The version is already published to the first repository.
	require.NoError(t, push(host+"/first"))

	// An already published version and an invalid reference don't stop the other references.
	err = push(host+"/first", "Invalid Reference", host+"/second:latest")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Invalid Reference")
	assert.True(t, published("second"))
}

func TestPushReproducible(t *testing.T) {
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	t.Setenv(sourceDateEpochEnv, "1766397600")

	server := httptest.NewServer(ggcrregistry.New(ggcrregistry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)
	host := strings.TrimPrefix(server.URL, "http://")

	policyFile, err := filepath.Abs("testdata/Policy.yaml")
	require.NoError(t, err)
	policy, err := LoadPolicyFile(policyFile)
	require.NoError(t, err)

	// A policy directory, which oras publishes as a tarball.
	store := t.TempDir()
	manifest := filepath.Join(store, "updatecli.d", "default.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(manifest), 0o755))
	require.NoError(t, os.WriteFile(manifest, []byte("name: test\n"), 0o600))

	digest := func(repository string, modTime time.Time) string {
		require.NoError(t, os.Chtimes(manifest, modTime, modTime))
		require.NoError(t, os.Chtimes(filepath.Dir(manifest), modTime, modTime))

		require.NoError(t, Push(PushData{
			PolicyReferenceNames: []string{host + "/" + repository},
			PolicyMetadataFile:   policyFile,
			ManifestsFiles:       []string{"updatecli.d"},
			DisableTLS:           true,
			FileStore:            store,
		}))

		ref, err := name.ParseReference(host+"/"+repository+":"+policy.Version, name.Insecure)
		require.NoError(t, err)
		descriptor, err := ggcrremote.Head(ref)
		require.NoError(t, err)
		return descriptor.Digest.String()
	}

	first := digest("first", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	second := digest("second", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	assert.Equal(t, first, second)
}
