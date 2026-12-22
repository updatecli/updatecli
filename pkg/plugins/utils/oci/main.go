// Package oci holds the registry code shared by the resource kinds of OCI artifacts:
// client options, manifest reading and not found errors. How a kind reads versions or
// changelogs from what it fetches stays in the kind.
package oci

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/plugins/utils/docker"
)

var (
	// ErrNotFound reports an artifact the registry doesn't hold.
	ErrNotFound = errors.New("not found")
)

// Manifest holds what Updatecli reads from an image index or manifest.
type Manifest struct {
	// Digest is the digest of the index or manifest.
	Digest v1.Hash
	// MediaType is the media type of the index or manifest.
	MediaType types.MediaType
	// ArtifactType is the "artifactType" field, or for OCI 1.0 manifests the config media type.
	ArtifactType string
	// Annotations are the annotations of the index or manifest.
	Annotations map[string]string
}

// Options returns the registry client options: the inline credentials when set, then the
// default Docker keychain, through the proxy aware transport.
func Options(keychain docker.InlineKeyChain) []remote.Option {
	keychains := []authn.Keychain{}
	if !keychain.Empty() {
		keychains = append(keychains, keychain)
	}
	keychains = append(keychains, authn.DefaultKeychain)

	return []remote.Option{
		remote.WithAuthFromKeychain(authn.NewMultiKeychain(keychains...)),
		remote.WithTransport(httpclient.ProxyOnlyTransport()),
	}
}

// IsStatus returns true if err is a registry response with the given status code.
func IsStatus(err error, code int) bool {
	var transportErr *transport.Error
	return errors.As(err, &transportErr) && transportErr.StatusCode == code
}

// GetManifest returns the index or manifest of ref, without resolving a platform.
// It returns ErrNotFound when the registry doesn't hold ref.
func GetManifest(ref name.Reference, options ...remote.Option) (*Manifest, error) {
	descriptor, err := remote.Get(ref, options...)
	if err != nil {
		if IsStatus(err, http.StatusNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get %s: %w", ref.Name(), err)
	}

	raw := struct {
		ArtifactType string `json:"artifactType"`
		Config       struct {
			MediaType string `json:"mediaType"`
		} `json:"config"`
		Annotations map[string]string `json:"annotations"`
	}{}
	if err := json.Unmarshal(descriptor.Manifest, &raw); err != nil {
		return nil, fmt.Errorf("parse the manifest of %s: %w", ref.Name(), err)
	}

	// OCI 1.1 manifests set "artifactType", older ones hold it in the config media type.
	artifactType := raw.ArtifactType
	if artifactType == "" {
		artifactType = raw.Config.MediaType
	}

	return &Manifest{
		Digest:       descriptor.Digest,
		MediaType:    descriptor.MediaType,
		ArtifactType: artifactType,
		Annotations:  raw.Annotations,
	}, nil
}

// SplitVersion returns the version of a value written "<version>", "<name>:<version>" or
// either followed by "@<digest>". It returns an empty string when the value holds no version.
func SplitVersion(value string) string {
	value, _, _ = strings.Cut(value, "@")

	// The last path segment holds the version; a colon before it is a registry port.
	if i := strings.LastIndex(value, "/"); i >= 0 {
		_, v, _ := strings.Cut(value[i+1:], ":")
		return v
	}

	if _, v, found := strings.Cut(value, ":"); found {
		return v
	}

	return value
}

// SplitDigest returns the digest of a value written "<value>@<digest>", or an empty string.
func SplitDigest(value string) string {
	_, digest, _ := strings.Cut(value, "@")
	return digest
}
