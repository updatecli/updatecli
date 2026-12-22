package helm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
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

// ociCreatedAnnotation is the manifest annotation the Helm client sets to the time a chart was pushed
const ociCreatedAnnotation = "org.opencontainers.image.created"

/*
getOCIRepoIndex returns a repository index holding the versions of an OCI Helm chart from
"from" to "to", both included, so the changelog is built from them as from the index of an
HTTP repository. An OCI registry hosts no index, but the config of a chart artifact holds the
metadata of its Chart.yaml, annotations included.

Only the tags parsed as a version within the range are read, and a tag that doesn't hold a
Helm chart, or can't be read, is left out of the index.
*/
func (c *Chart) getOCIRepoIndex(from, to string) (repo.IndexFile, error) {
	index := repo.IndexFile{Entries: map[string]repo.ChartVersions{}}

	refName := path.Join(strings.TrimPrefix(c.spec.URL, "oci://"), c.spec.Name)
	repository, err := name.NewRepository(refName)
	if err != nil {
		return index, fmt.Errorf("invalid OCI Helm chart %s: %w", refName, err)
	}

	fromVersion, err := semver.NewVersion(from)
	if err != nil {
		return index, fmt.Errorf("invalid version %q: %w", from, err)
	}

	var toVersion *semver.Version
	if to != "" {
		toVersion, err = semver.NewVersion(to)
		if err != nil {
			return index, fmt.Errorf("invalid version %q: %w", to, err)
		}
	}

	tags, err := remote.List(repository, c.options...)
	if err != nil {
		return index, fmt.Errorf("unable to list versions for OCI Helm chart %s: %w", repository, err)
	}

	for _, tag := range tags {
		// OCI tags can't hold "+", so Helm pushes the build metadata of 1.6.0+build.1
		// under the tag 1.6.0_build.1. The tag itself is still what the registry knows.
		version, err := semver.NewVersion(strings.ReplaceAll(tag, "_", "+"))
		if err != nil {
			continue
		}
		if version.LessThan(fromVersion) || (toVersion != nil && version.GreaterThan(toVersion)) {
			continue
		}

		chartVersion, err := c.getOCIChartVersion(repository, tag)
		if err != nil {
			log.Debugf("ignoring the OCI tag %q: %s", tag, err)
			continue
		}
		if chartVersion == nil {
			continue
		}

		index.Entries[c.spec.Name] = append(index.Entries[c.spec.Name], chartVersion)
	}

	return index, nil
}

// getOCIChartVersion returns the chart version a tag holds, or nil if the tag doesn't hold a Helm chart
func (c *Chart) getOCIChartVersion(repository name.Repository, tag string) (*repo.ChartVersion, error) {
	ref := repository.Tag(tag)

	descriptor, err := remote.Get(ref, c.options...)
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

	layer, err := remote.Layer(repository.Digest(manifest.Config.Digest.String()), c.options...)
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
		metadata.Version = strings.ReplaceAll(tag, "_", "+")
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
