package oci

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

// Metadata returns the values of keys set on the image ref points to, looking in this order at
// the index annotations, the annotations of the manifest for the platform the options select
// (linux/amd64 by default), then its config labels: a key set at several levels gets the first
// value. Keys set nowhere are left out. It returns ErrNotFound when the registry doesn't hold ref,
// and with any later error, the values found until then.
func Metadata(ref name.Reference, keys []string, options ...remote.Option) (map[string]string, error) {
	found := map[string]string{}

	add := func(values map[string]string) bool {
		for _, key := range keys {
			if _, ok := found[key]; ok {
				continue
			}
			if value := strings.TrimSpace(values[key]); value != "" {
				found[key] = value
			}
		}
		return len(found) == len(keys)
	}

	descriptor, err := remote.Get(ref, options...)
	if err != nil {
		if IsStatus(err, http.StatusNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get %s: %w", ref.Name(), err)
	}

	if descriptor.MediaType.IsIndex() {
		index, err := descriptor.ImageIndex()
		if err != nil {
			return found, fmt.Errorf("read the index of %s: %w", ref.Name(), err)
		}
		indexManifest, err := index.IndexManifest()
		if err != nil {
			return found, fmt.Errorf("read the index of %s: %w", ref.Name(), err)
		}
		if add(indexManifest.Annotations) {
			return found, nil
		}
	}

	// For an index, Image resolves the manifest of the platform the options select.
	image, err := descriptor.Image()
	if err != nil {
		return found, fmt.Errorf("read the image of %s: %w", ref.Name(), err)
	}

	manifest, err := image.Manifest()
	if err != nil {
		return found, fmt.Errorf("read the manifest of %s: %w", ref.Name(), err)
	}
	if add(manifest.Annotations) {
		return found, nil
	}

	config, err := image.ConfigFile()
	if err != nil {
		return found, fmt.Errorf("read the config of %s: %w", ref.Name(), err)
	}
	add(config.Config.Labels)

	return found, nil
}
