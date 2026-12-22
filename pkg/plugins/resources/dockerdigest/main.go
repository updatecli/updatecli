package dockerdigest

import (
	"strings"

	"github.com/go-viper/mapstructure/v2"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/resources/dockerimage"
	"github.com/updatecli/updatecli/pkg/plugins/utils/docker"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
)

/*
"dockerdigest" defines the specification for retrieving a container image digest from a registry.
It can be used as a "source" or a "condition".
*/
type Spec struct {
	// "architecture" defines the platform of the container image, as "<architecture>" or "<os>/<architecture>[/<variant>]".
	//
	// compatible:
	//   * source
	//
	// remark:
	//   * when unset, the source returns the digest of the image as stored in the registry,
	//     which is the image index digest for a multi platform image.
	//   * when set, the source returns the digest of the image matching the platform.
	//   * the os defaults to "linux" when only the architecture is set.
	//
	// example:
	//   * architecture: amd64
	//   * architecture: linux/arm64
	//   * architecture: linux/arm/v7
	//
	Architecture string `yaml:",omitempty"`
	// "image" defines the container image name.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// example:
	//   * image: updatecli/updatecli
	//   * image: ghcr.io/updatecli/updatecli
	//
	Image string `yaml:",omitempty" jsonschema:"required"`
	// "tag" defines the container image tag.
	//
	// compatible:
	//   * source
	//
	// default:
	//   latest
	//
	// remark:
	//   * a digest appended to the tag, as in "latest@sha256:...", is ignored.
	//
	// example:
	//   * tag: latest
	//   * tag: v0.1.0
	//
	Tag string `yaml:",omitempty"`
	// "digest" defines the container image digest to check.
	//
	// compatible:
	//   * condition
	//
	// default:
	//   the output of the associated source.
	//
	// remark:
	//   * it accepts "sha256:<digest>", "@sha256:<digest>" or "<tag>@sha256:<digest>".
	//
	// example:
	//   * digest: sha256:ce782db15ab5491c6c6178da8431b3db66988ccd11512034946a9667846952a6
	//
	Digest                string `yaml:",omitempty"`
	docker.InlineKeyChain `yaml:",inline" mapstructure:",squash"`
	// "hidetag" removes the tag from the source output.
	//
	// compatible:
	//   * source
	//
	// default:
	//   false
	//
	// remark:
	//   * when false, the source returns "<tag>@sha256:<digest>".
	//   * when true, the source returns "@sha256:<digest>".
	//
	HideTag bool `yaml:",omitempty"`
}

// DockerDigest defines a resource of kind "dockerDigest" to interact with a docker registry
type DockerDigest struct {
	spec    Spec
	options []remote.Option
}

// New returns a reference to a newly initialized DockerDigest object from a Spec
// or an error if the provided Spec triggers a validation error.
func New(spec interface{}) (*DockerDigest, error) {
	newSpec := Spec{}

	err := mapstructure.Decode(spec, &newSpec)
	if err != nil {
		return nil, err
	}

	newResource := &DockerDigest{
		spec: newSpec,
	}

	err = newSpec.Validate()
	if err != nil {
		return nil, err
	}

	os, architecture, variant := getOSArch(newSpec.Architecture)
	platform := v1.Platform{Architecture: architecture, OS: os}

	if variant != "" {
		platform.Variant = variant
	}

	newResource.options = append(oci.Options(newSpec.InlineKeyChain), remote.WithPlatform(platform))
	return newResource, nil

}

// Changelog returns the release notes after "from" up to "to", read from the forge hosting the
// source repository of the image, as the dockerimage resource does.
func (d *DockerDigest) Changelog(from, to string) *result.Changelogs {
	fromVersion, toVersion := d.changelogVersions(from, to)
	return dockerimage.Changelog(d.spec.Image, d.options, fromVersion, toVersion)
}

// changelogVersions returns the image versions "from" and "to" hold. With "hidetag", the source
// returns only the digest of spec.tag, so "to" gets the tag the source resolved.
func (d *DockerDigest) changelogVersions(from, to string) (fromVersion, toVersion dockerimage.ImageVersion) {
	toVersion = dockerimage.ParseImageVersion(d.spec.Image, to)
	if toVersion.Tag == "" {
		// The tag the source resolves: spec.tag without digest, or "latest" when unset.
		toVersion.Tag = "latest"
		if d.spec.Tag != "" {
			tag, _, _ := strings.Cut(d.spec.Tag, "@")
			toVersion.Tag = strings.TrimPrefix(tag, ":")
		}
	}

	return dockerimage.ParseImageVersion(d.spec.Image, from), toVersion
}

// getOSArch returns the os, architecture and variant from a string
func getOSArch(input string) (os, architecture, variant string) {

	if input == "" {
		return "linux", "amd64", ""
	}

	os = "linux"
	architecture = input
	variant = ""

	splitArchitecture := strings.Split(input, "/")

	if len(splitArchitecture) > 1 {
		os = splitArchitecture[0]
		architecture = splitArchitecture[1]
	}

	if len(splitArchitecture) > 2 {
		variant = splitArchitecture[2]
	}
	return os, architecture, variant
}

// ReportConfig returns a cleaned version of the configuration
// to identify the resource without any sensitive information or context specific data.
func (d *DockerDigest) ReportConfig() interface{} {
	return Spec{
		Image:        d.spec.Image,
		Tag:          d.spec.Tag,
		Digest:       d.spec.Digest,
		Architecture: d.spec.Architecture,
		HideTag:      d.spec.HideTag,
	}
}
