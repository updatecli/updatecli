package helm

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"helm.sh/helm/v3/pkg/registry"
)

var (
	// helmConfigMediaType is the media type of the config of an OCI artifact holding a Helm chart
	helmConfigMediaType types.MediaType = registry.ConfigMediaType
	// helmChartLayerMediaTypes are the media types of the chart content of an OCI artifact,
	// including the legacy one, as the Helm client accepts them
	helmChartLayerMediaTypes = []types.MediaType{
		registry.ChartLayerMediaType,
		registry.LegacyChartLayerMediaType,
	}
)

// OCISource return a Helm Chart version hosted on a OCI registry
func (c *Chart) OCISource(resultSource *result.Source) error {

	refName := filepath.Join(strings.TrimPrefix(c.spec.URL, "oci://"), c.spec.Name)

	repo, err := name.NewRepository(refName)
	if err != nil {
		return fmt.Errorf("invalid OCI Helm chart %s: %w", refName, err)
	}

	log.Debugf("Searching versions for Helm chart %q", repo)

	versions, err := remote.List(repo, c.options...)
	if err != nil {
		return fmt.Errorf("unable to list versions for OCI Helm chart %s: %w", repo, err)
	}

	/*
		An OCI repository can host other artifacts than Helm charts, and the tag of one of
		them can win the version filter, as the tag of the application image a chart deploys
		does. Only the artifact a tag points to tells a Helm chart, so the winner of the
		version filter is validated before being returned, and the tag of an artifact that
		isn't a Helm chart is removed from the selection.
	*/
	var skipped []string
	for {
		foundVersion, err := c.versionFilter.Search(versions)
		if err != nil {
			if len(skipped) > 0 {
				// The versions the filter selected so far were removed, as none of them is a Helm chart
				rejected := strings.Join(skipped, ", ")
				if len(skipped) > 3 {
					rejected = fmt.Sprintf("%s, and %d more", strings.Join(skipped[:3], ", "), len(skipped)-3)
				}
				return fmt.Errorf("no OCI Helm chart version found matching pattern %q in %s: none of the matching tags (%s) holds a Helm chart",
					c.versionFilter.Pattern, repo, rejected)
			}
			return fmt.Errorf("filtering OCI helm chart version: %w", err)
		}

		// The original version is the tag the registry holds, the parsed one may not be one
		tag := foundVersion.OriginalVersion
		if len(tag) == 0 {
			return fmt.Errorf("no OCI Helm chart version found matching pattern %q", c.versionFilter.Pattern)
		}

		chart, err := c.isHelmChart(repo, tag)
		if err != nil {
			return err
		}

		if !chart {
			log.Debugf("ignoring the OCI tag %q, as the artifact it identifies isn't a Helm chart", tag)
			skipped = append(skipped, tag)
			versions = slices.DeleteFunc(versions, func(v string) bool { return v == tag })
			continue
		}

		c.foundVersion = foundVersion
		break
	}

	version := c.foundVersion.GetVersion()

	resultSource.Information = version
	resultSource.Description = fmt.Sprintf("OCI version %q found matching pattern %q", version, c.versionFilter.Pattern)
	resultSource.Result = result.SUCCESS

	return nil
}

/*
isHelmChart reports whether the artifact a repository tag points to is a Helm chart. A Helm
chart is identified by the config and chart layers of its manifest, which are the media types
the Helm client pushes and accepts to pull. An image index, which only references other
manifests, is never a chart.

The media type of the manifest is read first with a HEAD request, which registries such as
Docker Hub don't count as a pull, so the tag of an image or an index is rejected without
fetching its manifest. Only an OCI manifest, or one whose media type the HEAD request didn't
tell, is fetched to read its config and layers.

A tag the registry doesn't know anymore, as one deleted since the tags were listed, isn't a
Helm chart. Any other error is returned, as when the registry fails to answer or the manifest
can't be read, so a tag is never removed from the selection without the registry having
answered.
*/
func (c *Chart) isHelmChart(repo name.Repository, tag string) (bool, error) {
	ref := repo.Tag(tag)

	// A failed HEAD request carries no detail, and some registries don't answer it fully,
	// so the manifest is fetched instead to tell the error or the media type
	head, err := remote.Head(ref, c.options...)
	if err == nil && !mayBeHelmChart(head.MediaType) {
		return false, nil
	}

	descriptor, err := remote.Get(ref, c.options...)
	if err != nil {
		if isManifestUnknown(err) {
			log.Debugf("the OCI tag %q isn't known to the registry anymore", tag)
			return false, nil
		}
		return false, fmt.Errorf("unable to get the manifest of the OCI artifact %s: %w", ref.Name(), err)
	}

	if !mayBeHelmChart(descriptor.MediaType) {
		return false, nil
	}

	manifest, err := v1.ParseManifest(bytes.NewReader(descriptor.Manifest))
	if err != nil {
		return false, fmt.Errorf("unable to read the manifest of the OCI artifact %s: %w", ref.Name(), err)
	}

	if manifest.Config.MediaType != helmConfigMediaType {
		return false, nil
	}

	return slices.ContainsFunc(manifest.Layers, func(layer v1.Descriptor) bool {
		return slices.Contains(helmChartLayerMediaTypes, layer.MediaType)
	}), nil
}

/*
mayBeHelmChart reports whether a manifest of the media type can hold a Helm chart. The Helm
client pushes a chart as an OCI manifest, so an index or a Docker manifest is never one. An
empty or unknown media type may be one, as a registry can answer one it doesn't recognize.
*/
func mayBeHelmChart(mediaType types.MediaType) bool {
	if mediaType.IsIndex() {
		return false
	}

	switch mediaType {
	case types.DockerManifestSchema1, types.DockerManifestSchema1Signed, types.DockerManifestSchema2:
		return false
	}

	return true
}

// isManifestUnknown reports whether the registry answered that the manifest of a tag doesn't exist
func isManifestUnknown(err error) bool {
	var terr *transport.Error
	if !errors.As(err, &terr) {
		return false
	}

	// A registry answering without a body tells nothing more than the status code, otherwise a
	// repository that doesn't exist anymore must not be mistaken for a tag that doesn't
	if len(terr.Errors) == 0 {
		return terr.StatusCode == http.StatusNotFound
	}

	return slices.ContainsFunc(terr.Errors, func(d transport.Diagnostic) bool {
		return d.Code == transport.ManifestUnknownErrorCode
	})
}
