package helm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/updatecli/updatecli/pkg/core/log"
	helm "helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/repo"
)

const (
	// ociCreatedAnnotation is the manifest annotation the Helm client sets to the time a chart was pushed
	ociCreatedAnnotation = "org.opencontainers.image.created"
	// ociChangelogTimeout bounds the registry requests made to build the changelog of an OCI chart
	ociChangelogTimeout = 30 * time.Second
	// ociChangelogMaxTags caps the chart versions read between the current and the target version,
	// as reading each one costs registry pulls
	ociChangelogMaxTags = 20
)

// ociTagToVersion returns the chart version a tag stands for. OCI tags can't hold "+", so Helm
// pushes the build metadata of 1.6.0+build.1 under the tag 1.6.0_build.1.
func ociTagToVersion(tag string) string {
	return strings.ReplaceAll(tag, "_", "+")
}

// ociTag is a registry tag and the version it stands for
type ociTag struct {
	tag     string
	version *semver.Version
}

/*
getOCIRepoIndex returns a repository index holding the versions of an OCI Helm chart from
"from" to "to", both included, so the changelog is built from them as from the index of an
HTTP repository. An OCI registry hosts no index, but the config of a chart artifact holds the
metadata of its Chart.yaml, annotations included.

Only the tags parsed as a version within the range are read, and a tag that doesn't hold a
Helm chart, or can't be read, is left out of the index. When "from" isn't a version, only
"to" is read, so the target chart can still be described. At most ociChangelogMaxTags
versions are read: "from", "to" and the newest versions between them. The number of versions
left out of the range is returned too.
*/
func (c *Chart) getOCIRepoIndex(ctx context.Context, from, to string) (repo.IndexFile, int, error) {
	index := repo.IndexFile{Entries: map[string]repo.ChartVersions{}}

	refName := path.Join(strings.TrimPrefix(c.spec.URL, "oci://"), c.spec.Name)
	repository, err := name.NewRepository(refName)
	if err != nil {
		return index, 0, fmt.Errorf("invalid OCI Helm chart %s: %w", refName, err)
	}

	var toVersion *semver.Version
	if to != "" {
		toVersion, err = semver.NewVersion(to)
		if err != nil {
			return index, 0, fmt.Errorf("invalid version %q: %w", to, err)
		}
	}

	// A target can report any value, or none, as the current version
	fromVersion, err := semver.NewVersion(from)
	if err != nil {
		if toVersion == nil {
			return index, 0, fmt.Errorf("invalid version %q: %w", from, err)
		}
		log.Debugf("%q isn't a version, only the OCI Helm chart version %q is read", from, to)
		fromVersion = toVersion
	}

	options := append(slices.Clone(c.options), remote.WithContext(ctx))

	tags, err := remote.List(repository, options...)
	if err != nil {
		return index, 0, fmt.Errorf("unable to list versions for OCI Helm chart %s: %w", repository, err)
	}

	var candidates []ociTag
	for _, tag := range tags {
		version, err := semver.NewVersion(ociTagToVersion(tag))
		if err != nil {
			continue
		}
		// The current and the target versions are always read, even if the update is a downgrade
		// and nothing lies in the range between them
		inRange := !version.LessThan(fromVersion) && (toVersion == nil || !version.GreaterThan(toVersion))
		if !inRange && !sameOCIVersion(version, fromVersion) && !sameOCIVersion(version, toVersion) {
			continue
		}
		candidates = append(candidates, ociTag{tag: tag, version: version})
	}

	capped, omitted := capOCITags(candidates, fromVersion, toVersion)
	for _, candidate := range capped {
		chartVersion, err := c.getOCIChartVersion(repository, candidate.tag, options)
		if err != nil {
			// Once the deadline is reached, every request fails, and the index would miss versions
			if ctxErr := ctx.Err(); ctxErr != nil {
				return index, omitted, fmt.Errorf("unable to read OCI Helm chart %s: %w", repository, ctxErr)
			}
			log.Debugf("ignoring the OCI tag %q: %s", candidate.tag, err)
			continue
		}
		if chartVersion == nil {
			continue
		}

		index.Entries[c.spec.Name] = append(index.Entries[c.spec.Name], chartVersion)
	}

	return index, omitted, nil
}

/*
capOCITags returns at most ociChangelogMaxTags tags, newest first. The newest tags are kept,
as they lead to the target version, and so are the tags of "from", which the forge
releases are searched from, and of "to". Those are matched by their full version, build
metadata included, and count within the same budget as the other tags.
*/
func capOCITags(candidates []ociTag, fromVersion, toVersion *semver.Version) ([]ociTag, int) {
	slices.SortStableFunc(candidates, func(a, b ociTag) int {
		return b.version.Compare(a.version)
	})

	if len(candidates) <= ociChangelogMaxTags {
		return candidates, 0
	}

	// One tag per endpoint is reserved, so other spellings of the same version can't push
	// the current or the target version out. Further spellings compete like any other tag.
	reservedAt := map[int]bool{}
	for _, endpoint := range []*semver.Version{fromVersion, toVersion} {
		if i := endpointOCITag(candidates, endpoint); i >= 0 {
			reservedAt[i] = true
		}
	}
	var reserved, others []ociTag
	for i, candidate := range candidates {
		if reservedAt[i] {
			reserved = append(reserved, candidate)
		} else {
			others = append(others, candidate)
		}
	}

	room := ociChangelogMaxTags - len(reserved)
	omitted := 0
	if len(others) > room {
		for _, dropped := range others[room:] {
			// The changelog only lists versions newer than "from", so other spellings of
			// "from" aren't missing from it
			if dropped.version.GreaterThan(fromVersion) {
				omitted++
			}
		}
		others = others[:room]
	}

	log.Debugf("only %d of %d OCI Helm chart versions are read for the changelog", len(others)+len(reserved), len(candidates))

	capped := append(others, reserved...)
	slices.SortStableFunc(capped, func(a, b ociTag) int {
		return b.version.Compare(a.version)
	})

	return capped, omitted
}

/*
endpointOCITag returns the index of the tag reserved for an endpoint version: the tag spelled
like the endpoint, else the first tag of the same version, or -1. A tag can't hold "+", which
is stored as "_", so the endpoint's own tag is known.
*/
func endpointOCITag(candidates []ociTag, endpoint *semver.Version) int {
	if endpoint == nil {
		return -1
	}
	exact := strings.ReplaceAll(endpoint.Original(), "+", "_")
	if i := slices.IndexFunc(candidates, func(c ociTag) bool { return c.tag == exact }); i >= 0 {
		return i
	}
	return slices.IndexFunc(candidates, func(c ociTag) bool { return sameOCIVersion(c.version, endpoint) })
}

// sameOCIVersion tells if two versions are the same, build metadata included
func sameOCIVersion(a, b *semver.Version) bool {
	return a != nil && b != nil && a.String() == b.String()
}

// getOCIChartVersion returns the chart version a tag holds, or nil if the tag doesn't hold a Helm chart
func (c *Chart) getOCIChartVersion(repository name.Repository, tag string, options []remote.Option) (*repo.ChartVersion, error) {
	ref := repository.Tag(tag)

	// A HEAD request, which registries such as Docker Hub don't count as a pull, rejects the
	// tag of an image or an index without fetching its manifest. A failed one carries no
	// detail, so the manifest is fetched instead, as isHelmChart does.
	head, err := remote.Head(ref, options...)
	if err == nil && !mayBeHelmChart(head.MediaType) {
		return nil, nil
	}

	descriptor, err := remote.Get(ref, options...)
	if err != nil {
		return nil, fmt.Errorf("unable to get the manifest of %s: %w", ref.Name(), err)
	}

	if !mayBeHelmChart(descriptor.MediaType) {
		return nil, nil
	}

	manifest, err := v1.ParseManifest(bytes.NewReader(descriptor.Manifest))
	if err != nil {
		return nil, fmt.Errorf("unable to read the manifest of %s: %w", ref.Name(), err)
	}

	if manifest.Config.MediaType != helmConfigMediaType {
		return nil, nil
	}

	layer, err := remote.Layer(repository.Digest(manifest.Config.Digest.String()), options...)
	if err != nil {
		return nil, fmt.Errorf("unable to get the config of %s: %w", ref.Name(), err)
	}

	// The config is stored as is, so the compressed content of the blob is the config itself
	reader, err := layer.Compressed()
	if err != nil {
		return nil, fmt.Errorf("unable to get the config of %s: %w", ref.Name(), err)
	}
	defer reader.Close()

	config, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("unable to read the config of %s: %w", ref.Name(), err)
	}

	var metadata helm.Metadata
	if err := json.Unmarshal(config, &metadata); err != nil {
		return nil, fmt.Errorf("unable to parse the config of %s: %w", ref.Name(), err)
	}

	if metadata.Version == "" {
		metadata.Version = ociTagToVersion(tag)
	}

	chartVersion := &repo.ChartVersion{
		Metadata: &metadata,
		URLs:     []string{fmt.Sprintf("oci://%s:%s", repository.Name(), tag)},
	}

	if created, ok := manifest.Annotations[ociCreatedAnnotation]; ok {
		if t, err := time.Parse(time.RFC3339, created); err == nil {
			chartVersion.Created = t
		}
	}

	return chartVersion, nil
}
