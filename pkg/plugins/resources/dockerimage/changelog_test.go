package dockerimage

import (
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
)

// forgeSearch records the arguments of a stubbed forge search.
type forgeSearch struct {
	source, from, to string
}

// stubForge replaces the forge search for the test, recording its calls.
func stubForge(t *testing.T) *[]forgeSearch {
	t.Helper()

	calls := &[]forgeSearch{}
	previous := searchForge
	searchForge = func(source, from, to string) *result.Changelogs {
		*calls = append(*calls, forgeSearch{source: source, from: from, to: to})
		return &result.Changelogs{{Title: to}}
	}
	t.Cleanup(func() { searchForge = previous })

	return calls
}

// pushLabeledImage pushes an image with the given config labels and returns its digest.
func pushLabeledImage(t *testing.T, reference string, labels map[string]string) string {
	t.Helper()

	img, err := random.Image(64, 1)
	require.NoError(t, err)
	config, err := img.ConfigFile()
	require.NoError(t, err)
	config = config.DeepCopy()
	config.Config.Labels = labels
	img, err = mutate.ConfigFile(img, config)
	require.NoError(t, err)

	ref, err := name.ParseReference(reference)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, img))

	digest, err := img.Digest()
	require.NoError(t, err)
	return digest.String()
}

func TestChangelog(t *testing.T) {
	reg := newTestRegistry(t)
	source := "https://github.com/owner/app"

	pushLabeledImage(t, reg.host+"/app:1.0-alpine", map[string]string{sourceKey: source, versionKey: "1.0.0"})
	digest := pushLabeledImage(t, reg.host+"/app:1.1-alpine", map[string]string{sourceKey: source, versionKey: "1.1.0"})
	pushLabeledImage(t, reg.host+"/app:2.0", map[string]string{sourceKey: source})
	pushLabeledImage(t, reg.host+"/nosource:1.0", map[string]string{versionKey: "1.0.0"})

	testdata := []struct {
		name     string
		image    string
		from     string
		to       string
		expected []forgeSearch
	}{
		{
			name:     "versions from the labels, as a compose target holds the image",
			image:    "app",
			from:     reg.host + "/app:1.0-alpine",
			to:       "1.1-alpine",
			expected: []forgeSearch{{source: source, from: "1.0.0", to: "1.1.0"}},
		},
		{
			name:     "pinned digests, the current one no longer in the registry",
			image:    "app",
			from:     "1.0-alpine@sha256:0000000000000000000000000000000000000000000000000000000000000000",
			to:       "1.1-alpine@" + digest,
			expected: []forgeSearch{{source: source, from: "1.0.0", to: "1.1.0"}},
		},
		{
			name:     "current version unknown, as a Dockerfile target reports it",
			image:    "app",
			from:     "unknown",
			to:       "1.1-alpine",
			expected: []forgeSearch{{source: source, from: "unknown", to: "1.1.0"}},
		},
		{
			name:     "tags when the image tells no version",
			image:    "app",
			from:     "1.1-alpine",
			to:       "2.0",
			expected: []forgeSearch{{source: source, from: "1.1-alpine", to: "2.0"}},
		},
		{name: "no source", image: "nosource", from: "0.9", to: "1.0"},
		{name: "missing image", image: "app", from: "1.0-alpine", to: "9.9"},
		{name: "no version", image: "app", from: "1.0-alpine", to: ""},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubForge(t)

			// A new resource, as the pipeline creates to retrieve the changelog
			di, err := New(Spec{Image: reg.host + "/" + tt.image})
			require.NoError(t, err)

			got := di.Changelog(tt.from, tt.to)
			assert.Equal(t, tt.expected, append([]forgeSearch(nil), *calls...))
			if tt.expected == nil {
				assert.Nil(t, got)
			}
		})
	}
}

func TestChangelogReadsCurrentImageOnlyWithVersion(t *testing.T) {
	reg := newTestRegistry(t)
	pushLabeledImage(t, reg.host+"/app:1.0", map[string]string{sourceKey: "https://github.com/owner/app"})
	pushLabeledImage(t, reg.host+"/app:2.0", map[string]string{sourceKey: "https://github.com/owner/app"})
	stubForge(t)

	di, err := New(Spec{Image: reg.host + "/app"})
	require.NoError(t, err)
	di.Changelog("1.0", "2.0")

	_, requested := reg.requested.Load("1.0")
	assert.False(t, requested, "the current image is read only when the new one sets a version")
}

func TestChangelogPlatform(t *testing.T) {
	reg := newTestRegistry(t)
	source := "https://github.com/owner/app"

	ref, err := name.ParseReference(reg.host + "/app:1.0")
	require.NoError(t, err)

	images := map[string]v1.Image{}
	for _, arch := range []string{"amd64", "arm64"} {
		img, err := random.Image(64, 1)
		require.NoError(t, err)
		config, err := img.ConfigFile()
		require.NoError(t, err)
		config = config.DeepCopy()
		config.Config.Labels = map[string]string{sourceKey: source, versionKey: "1.0.0-" + arch}
		images[arch], err = mutate.ConfigFile(img, config)
		require.NoError(t, err)
	}
	index := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: images["amd64"], Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}}},
		mutate.IndexAddendum{Add: images["arm64"], Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}},
	)
	require.NoError(t, remote.WriteIndex(ref, index))

	calls := stubForge(t)
	di, err := New(Spec{Image: reg.host + "/app", Architecture: "arm64"})
	require.NoError(t, err)
	di.Changelog("", "1.0")

	assert.Equal(t, []forgeSearch{{source: source, to: "1.0.0-arm64"}}, *calls)
}

func TestParseImageVersion(t *testing.T) {
	testdata := []struct {
		value    string
		expected ImageVersion
	}{
		{value: "1.25", expected: ImageVersion{Tag: "1.25"}},
		{value: "1.25@sha256:abc", expected: ImageVersion{Tag: "1.25", Digest: "sha256:abc"}},
		{value: "@sha256:abc", expected: ImageVersion{Digest: "sha256:abc"}},
		{value: "nginx:1.25", expected: ImageVersion{Tag: "1.25"}},
		{value: "docker.io/library/nginx:1.25@sha256:abc", expected: ImageVersion{Tag: "1.25", Digest: "sha256:abc"}},
		{value: "nginx", expected: ImageVersion{Tag: "nginx"}},
		{value: "library/nginx", expected: ImageVersion{}},
		{value: "unknown", expected: ImageVersion{Tag: "unknown"}},
		{value: "", expected: ImageVersion{}},
	}

	for _, tt := range testdata {
		assert.Equal(t, tt.expected, ParseImageVersion("nginx", tt.value), tt.value)
	}

	assert.Equal(t, ImageVersion{Tag: "1.0"}, ParseImageVersion("localhost:5000/app", "localhost:5000/app:1.0"))
	assert.Equal(t, ImageVersion{Tag: "1.0"}, ParseImageVersion("localhost:5000/app", "1.0"))
}
