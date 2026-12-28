package oci

import (
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	ggcrregistry "github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	sourceKey  string = "org.opencontainers.image.source"
	versionKey string = "org.opencontainers.image.version"
)

// testImage returns a random image with the given config labels and manifest annotations.
func testImage(t *testing.T, labels, annotations map[string]string) v1.Image {
	t.Helper()

	img, err := random.Image(64, 1)
	require.NoError(t, err)

	config, err := img.ConfigFile()
	require.NoError(t, err)
	config.Config.Labels = labels
	img, err = mutate.ConfigFile(img, config)
	require.NoError(t, err)

	return mutate.Annotations(img, annotations).(v1.Image)
}

func TestMetadata(t *testing.T) {
	server := httptest.NewServer(ggcrregistry.New(ggcrregistry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)
	host := strings.TrimPrefix(server.URL, "http://")

	ref := func(tag string) name.Reference {
		r, err := name.ParseReference(host+"/app:"+tag, name.Insecure)
		require.NoError(t, err)
		return r
	}

	// An image with labels only, as docker/metadata-action sets them by default.
	require.NoError(t, remote.Write(ref("labels"), testImage(t, map[string]string{
		sourceKey:  "https://github.com/owner/app",
		versionKey: "1.0.0",
	}, nil)))

	// Manifest annotations come before labels.
	require.NoError(t, remote.Write(ref("annotations"), testImage(t,
		map[string]string{sourceKey: "https://github.com/owner/label", versionKey: "1.0.0"},
		map[string]string{sourceKey: "https://github.com/owner/annotation"},
	)))

	// An index whose annotation comes first, and whose platforms differ.
	index := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{
			Add:        testImage(t, map[string]string{versionKey: "1.0.0-amd64"}, nil),
			Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}},
		},
		mutate.IndexAddendum{
			Add:        testImage(t, map[string]string{versionKey: "1.0.0-arm64"}, nil),
			Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}},
		},
	)
	index = mutate.Annotations(index, map[string]string{sourceKey: "https://github.com/owner/index"}).(v1.ImageIndex)
	require.NoError(t, remote.WriteIndex(ref("index"), index))

	keys := []string{sourceKey, versionKey}

	got, err := Metadata(ref("labels"), keys)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{sourceKey: "https://github.com/owner/app", versionKey: "1.0.0"}, got)

	got, err = Metadata(ref("annotations"), keys)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{sourceKey: "https://github.com/owner/annotation", versionKey: "1.0.0"}, got)

	got, err = Metadata(ref("index"), keys)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{sourceKey: "https://github.com/owner/index", versionKey: "1.0.0-amd64"}, got)

	got, err = Metadata(ref("index"), keys, remote.WithPlatform(v1.Platform{OS: "linux", Architecture: "arm64"}))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{sourceKey: "https://github.com/owner/index", versionKey: "1.0.0-arm64"}, got)

	got, err = Metadata(ref("labels"), []string{"org.example.missing"})
	require.NoError(t, err)
	assert.Empty(t, got)

	_, err = Metadata(ref("missing"), keys)
	assert.ErrorIs(t, err, ErrNotFound)
}
