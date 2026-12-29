package dockerimage

import (
	"errors"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

const (
	// sourceKey is the OCI annotation, or label, holding the URL of the image source repository.
	sourceKey string = "org.opencontainers.image.source"
	// versionKey is the OCI annotation, or label, holding the version of the packaged software.
	versionKey string = "org.opencontainers.image.version"
)

var (
	// searchForge retrieves the release notes between two versions of a repository on a known
	// forge. It is a variable so the tests can stub the forge APIs.
	searchForge = forge.Search
)

// ImageVersion identifies a version of an image by its tag, its digest, or both.
type ImageVersion struct {
	Tag    string
	Digest string
}

// ParseImageVersion returns the version of image held by value, written "<tag>", "<image>:<tag>",
// or either followed by "@<digest>", as sources output and targets hold them. A value without
// path nor colon, such as "unknown", is a tag.
func ParseImageVersion(image, value string) ImageVersion {
	value, digest, _ := strings.Cut(strings.TrimSpace(value), "@")
	if value == "" {
		return ImageVersion{Digest: digest}
	}

	// A value without path nor colon is a tag, as sources output it.
	if !strings.ContainsAny(value, "/:") {
		return ImageVersion{Tag: value, Digest: digest}
	}

	// The last path segment holds the tag; a colon before it is a registry port.
	repository, tag := value, ""
	segment := strings.LastIndex(value, "/") + 1
	if i := strings.LastIndex(value[segment:], ":"); i >= 0 {
		repository, tag = value[:segment+i], value[segment+i+1:]
	}

	want, errWant := name.NewRepository(image, name.WeakValidation)
	got, errGot := name.NewRepository(repository, name.WeakValidation)
	if errWant == nil && errGot == nil && want.Name() == got.Name() {
		return ImageVersion{Tag: tag, Digest: digest}
	}

	return ImageVersion{Tag: value, Digest: digest}
}

// Changelog returns the release notes after "from" up to "to", read from the forge hosting
// the source repository of the image the "org.opencontainers.image.source" annotation or label
// of "to" names. The versions are the "org.opencontainers.image.version" of the images when
// "to" sets it, or else their tags. It returns nil when the image names no source on a known forge.
func (di *DockerImage) Changelog(from, to string) *result.Changelogs {
	arch := ""
	if len(di.spec.Architectures) > 0 {
		arch = di.spec.Architectures[0]
	}

	return Changelog(di.spec.Image, di.remoteOptions(arch), ParseImageVersion(di.spec.Image, from), ParseImageVersion(di.spec.Image, to))
}

// Changelog returns the release notes between two versions of image, as DockerImage.Changelog
// describes, reading the images with options.
func Changelog(image string, options []remote.Option, from, to ImageVersion) *result.Changelogs {
	if to.Tag == "" && to.Digest == "" {
		log.Debugf("no version of the image %s to retrieve the changelog of", image)
		return nil
	}

	toMetadata, err := imageMetadata(image, to, options)
	if err != nil {
		log.Debugf("reading the source of the image %s: %s", image, err)
	}

	source := toMetadata[sourceKey]
	if source == "" {
		log.Debugf("no %s annotation or label on the image %s, so no changelog", sourceKey, image)
		return nil
	}

	toVersion := to.Tag
	fromVersion := from.Tag
	// Image tags often differ from release versions, such as "1.27-alpine" for "1.27.3".
	// Only when "to" tells its version is "from" read, so images without the key cost no request.
	if version := toMetadata[versionKey]; version != "" {
		toVersion = version
		if from.Tag != "" || from.Digest != "" {
			fromMetadata, err := imageMetadata(image, from, options)
			if errors.Is(err, oci.ErrNotFound) && from.Digest != "" && from.Tag != "" {
				// The registry may no longer hold the digest the target pinned, while the tag
				// still tells the version.
				fromMetadata, err = imageMetadata(image, ImageVersion{Tag: from.Tag}, options)
			}
			switch {
			case errors.Is(err, oci.ErrNotFound):
				log.Debugf("no image %s for the current version %q", image, from.Tag)
			case err != nil:
				log.Debugf("reading the version of the image %s: %s", image, err)
			}
			if version := fromMetadata[versionKey]; version != "" {
				fromVersion = version
			}
		}
	}

	if toVersion == "" {
		log.Debugf("no version of the image %s to retrieve the changelog of", image)
		return nil
	}

	log.Debugf("searching the release notes of %s from %q to %q", redact.URL(source), fromVersion, toVersion)

	// The forge package ignores hosts it doesn't know, so an unsupported forge isn't queried.
	return searchForge(source, fromVersion, toVersion)
}

// imageMetadata returns the source and version of an image version, by digest when it has one.
func imageMetadata(image string, v ImageVersion, options []remote.Option) (map[string]string, error) {
	reference := image + ":" + v.Tag
	if v.Digest != "" {
		reference = image + "@" + v.Digest
	}

	ref, err := name.ParseReference(reference)
	if err != nil {
		return nil, err
	}

	return oci.Metadata(ref, []string{sourceKey, versionKey}, options...)
}
