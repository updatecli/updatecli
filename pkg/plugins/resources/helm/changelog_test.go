package helm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	helmchart "helm.sh/helm/v3/pkg/chart"
	helmregistry "helm.sh/helm/v3/pkg/registry"
)

func TestChangelog(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		spec Spec
		// indexFile, when set, is served as the repository index.yaml from a
		// local server instead of fetching spec.URL, so the test does not break
		// when the upstream repository regenerates its index.
		indexFile           string
		requiresGithubToken bool
		expected            *result.Changelogs
	}{
		{
			name: "Valid chart with single changelog information in artifacthub.io/changes annotation",
			spec: Spec{
				URL:  "https://charts.jenkins.io",
				Name: "jenkins",
			},
			from: "5.8.15",
			to:   "5.8.16",
			expected: &result.Changelogs{
				{
					Title:       "5.8.16",
					Body:        "\n* Update `docker.io/kiwigrid/k8s-sidecar` to version `1.30.1`\n",
					PublishedAt: "2025-02-21 19:29:15.858414421 +0000 UTC",
				},
			},
		},
		{
			name: "Another valid chart with single changelog information in artifacthub.io/changes annotation",
			spec: Spec{
				URL:  "https://kubernetes.github.io/ingress-nginx",
				Name: "ingress-nginx",
			},
			from: "4.11.3",
			to:   "4.11.4",
			expected: &result.Changelogs{
				{
					Title:       "4.11.4",
					Body:        "\n* CI: Fix chart testing. (#12259)\n* Update Ingress-Nginx version controller-v1.11.4\n",
					PublishedAt: "2024-12-30 17:36:51.265913014 +0000 UTC",
				},
			},
		},
		{
			name: "Another valid chart with multiple changelog information in artifacthub.io/changes annotation",
			spec: Spec{
				URL:  "https://kubernetes.github.io/ingress-nginx",
				Name: "ingress-nginx",
			},
			from: "4.8.2",
			to:   "4.9.1",
			expected: &result.Changelogs{
				{
					Title:       "4.9.1",
					Body:        "\n* update web hook cert gen to latest release v20231226-1a7112e06\n* Update Ingress-Nginx version controller-v1.9.6\n",
					PublishedAt: "2024-01-27 07:46:15.322503526 +0000 UTC",
				},
				{
					Title:       "4.9.0",
					Body:        "\n* Add controller.metrics.serviceMonitor.annotations in Helm chart\n* fix(labels): use complete labels variable on default-backend deployment\n* chart: allow setting allocateLoadBalancerNodePorts (#10693)\n* [release-1.9] feat(helm): add documentation about metric args (#10695)\n* Update Ingress-Nginx version controller-v1.9.5\n",
					PublishedAt: "2023-12-21 09:56:02.468166669 +0000 UTC",
				},
				{
					Title:       "4.8.3",
					Body:        "\n* Update Ingress-Nginx version controller-v1.9.4\n",
					PublishedAt: "2023-10-25 16:35:51.248987678 +0000 UTC",
				},
			},
		},
		{
			name: "Valid chart with rich changelog string in annotation",
			spec: Spec{
				Name: "kyverno",
			},
			indexFile: "testdata/kyverno-index.yaml",
			from:      "3.3.4",
			to:        "3.3.5",
			expected: &result.Changelogs{
				{
					Title:       "3.3.5",
					PublishedAt: "2026-11-02 22:41:10.363978005 +0000 UTC",
					Body:        "\n## Added\n\n* added a new option .reportsController.sanityChecks to disable checks for policy reports crds\n\n## Fixed\n\n* fix validation error in validate.yaml\n* fixed global image registry config by introducing *.image.defaultRegistry.\n",
				},
			},
		},
		{
			name: "Valid chart with multiple changelog information in artifacthub.io/changes annotation",
			spec: Spec{
				URL:  "https://charts.jenkins.io",
				Name: "jenkins",
			},
			from: "5.8.14",
			to:   "5.8.16",
			expected: &result.Changelogs{
				{
					Title:       "5.8.16",
					Body:        "\n* Update `docker.io/kiwigrid/k8s-sidecar` to version `1.30.1`\n",
					PublishedAt: "2025-02-21 19:29:15.858414421 +0000 UTC",
				},
				{
					Title:       "5.8.15",
					Body:        "\n* Update `kubernetes` to version `4313.va_9b_4fe2a_0e34`\n",
					PublishedAt: "2025-02-20 08:48:55.363415299 +0000 UTC",
				},
			},
		},
		{
			name: "Chart with changelog information in github releases and artifacthub.io/links annotation",
			spec: Spec{
				URL:  "https://prometheus-community.github.io/helm-charts",
				Name: "kube-prometheus-stack",
			},
			from: "69.7.0",
			to:   "69.7.1",
			expected: &result.Changelogs{
				{
					Title:       "kube-prometheus-stack-69.7.1",
					Body:        "kube-prometheus-stack collects Kubernetes manifests, Grafana dashboards, and Prometheus rules combined with documentation and scripts to provide easy to operate end-to-end Kubernetes cluster monitoring with Prometheus using the Prometheus Operator.\n\n## What's Changed\n* [kube-prometheus-stack] Fix indentation for the nameValidationScheme field in Prometheus CR by @sviatlo in https://github.com/prometheus-community/helm-charts/pull/5400\n\n\n**Full Changelog**: https://github.com/prometheus-community/helm-charts/compare/prometheus-pingdom-exporter-3.0.2...kube-prometheus-stack-69.7.1",
					PublishedAt: "2025-03-03 10:56:56 +0000 UTC",
					URL:         "https://github.com/prometheus-community/helm-charts/releases/tag/kube-prometheus-stack-69.7.1",
				},
			},
			requiresGithubToken: true,
		},
		{
			name: "Chart with changelog information in github releases and artifacthub.io/links annotation. Multiple releases",
			spec: Spec{
				URL:  "https://prometheus-community.github.io/helm-charts",
				Name: "prometheus-operator-crds",
			},
			from: "17.0.2",
			to:   "18.0.1",
			expected: &result.Changelogs{
				{
					Title:       "prometheus-operator-crds-18.0.1",
					Body:        "A Helm chart that collects custom resource definitions (CRDs) from the Prometheus Operator, allowing for seamless integration with GitOps tools \n\n## What's Changed\n* [prometheus-operator-crds] bump to v0.80.1 by @DrFaust92 in https://github.com/prometheus-community/helm-charts/pull/5355\n\n\n**Full Changelog**: https://github.com/prometheus-community/helm-charts/compare/kube-prometheus-stack-69.5.0...prometheus-operator-crds-18.0.1",
					URL:         "https://github.com/prometheus-community/helm-charts/releases/tag/prometheus-operator-crds-18.0.1",
					PublishedAt: "2025-02-25 08:36:34 +0000 UTC",
				},
				{
					Title:       "prometheus-operator-crds-18.0.0",
					Body:        "A Helm chart that collects custom resource definitions (CRDs) from the Prometheus Operator, allowing for seamless integration with GitOps tools \n\n## What's Changed\n* [prometheus-operator-crds] bump prometheus-operator to 'v0.80.0' by @sebastiangaiser in https://github.com/prometheus-community/helm-charts/pull/5289\n\n\n**Full Changelog**: https://github.com/prometheus-community/helm-charts/compare/kube-prometheus-stack-69.1.0...prometheus-operator-crds-18.0.0",
					PublishedAt: "2025-02-06 16:13:44 +0000 UTC",
					URL:         "https://github.com/prometheus-community/helm-charts/releases/tag/prometheus-operator-crds-18.0.0",
				},
			},
			requiresGithubToken: true,
		},
		{
			name: "Chart without changes annotation",
			spec: Spec{
				URL:  "https://kubernetes.github.io/autoscaler",
				Name: "cluster-autoscaler",
			},
			from: "9.46.1",
			to:   "9.46.2",
			expected: &result.Changelogs{
				{
					Title:       "9.46.1",
					Body:        "\nRemark: We couldn't identify a way to automatically retrieve changelog information.\nPlease use following information to take informed decision\n\nHelm Chart: cluster-autoscaler\nScales Kubernetes worker nodes within autoscaling groups.\nProject Home: https://github.com/kubernetes/autoscaler\n\nVersion created on the 2025-02-25 01:26:59.960231386 &#43;0000 UTC\n\nSources:\n\n* https://github.com/kubernetes/autoscaler/tree/master/cluster-autoscaler\n\n\n\nURL:\n\n* https://github.com/kubernetes/autoscaler/releases/download/cluster-autoscaler-chart-9.46.2/cluster-autoscaler-9.46.2.tgz\n\n\n",
					PublishedAt: "2025-02-25 01:26:59.960231386 +0000 UTC",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.requiresGithubToken {
				if os.Getenv("GITHUB_TOKEN") == "" && os.Getenv("UPDATECLI_GITHUB_TOKEN") == "" {
					t.Skip("Skipping test because GITHUB_TOKEN is not set")
				}
			}
			if tt.indexFile != "" {
				index, err := os.ReadFile(tt.indexFile)
				require.NoError(t, err)

				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = w.Write(index)
				}))
				t.Cleanup(server.Close)

				tt.spec.URL = server.URL
			}

			chart, err := New(tt.spec)
			assert.NoError(t, err)

			// To speed up the process, we don't call the source to get the latest version
			chart.foundVersion.OriginalVersion = tt.to

			changelog := chart.Changelog(tt.from, tt.to)
			if tt.expected == nil && changelog == nil {
				return
			}

			assert.EqualExportedValues(t, tt.expected, changelog)

		})
	}
}

func TestChangelogOCI(t *testing.T) {
	reg := newOCITestRegistry(t)
	reg.push(t, ociArtifact{tag: "1.4.0", kind: "image"})
	reg.pushChart(t, "1.5.0", map[string]string{artifactHubChangesAnnotation: "- kind: added\n  description: old change\n"})
	reg.pushChart(t, "1.6.0", map[string]string{artifactHubChangesAnnotation: "- kind: fixed\n  description: oci change\n"})
	reg.pushChart(t, "1.7.0", map[string]string{artifactHubChangesAnnotation: "- kind: added\n  description: newer change\n"})
	reg.pushChart(t, "2.0.0", nil)
	// The tag of an image shares the repository, and must be left out of the changelog
	reg.push(t, ociArtifact{tag: "1.6.5", kind: "image"})

	newChart := func(foundVersion string) *Chart {
		chart, err := New(Spec{
			URL:  "oci://" + reg.host + "/charts",
			Name: "app",
		})
		require.NoError(t, err)
		chart.foundVersion.OriginalVersion = foundVersion
		return chart
	}

	t.Run("artifact hub annotations", func(t *testing.T) {
		changelogs := newChart("1.7.0").Changelog("1.5.0", "1.7.0")
		require.NotNil(t, changelogs)
		require.Len(t, *changelogs, 2)

		var bodies []string
		for _, changelog := range *changelogs {
			bodies = append(bodies, changelog.Title+":"+changelog.Body)
		}
		joined := strings.Join(bodies, "\n")
		assert.Contains(t, joined, "1.6.0:\n## Fixed\n\n* oci change")
		assert.Contains(t, joined, "1.7.0:\n## Added\n\n* newer change")
		assert.NotContains(t, joined, "old change")
		assert.Equal(t, "2024-05-01 10:00:00 +0000 UTC", (*changelogs)[0].PublishedAt)
	})

	t.Run("fallback to the chart information", func(t *testing.T) {
		changelogs := newChart("2.0.0").Changelog("1.7.0", "2.0.0")
		require.NotNil(t, changelogs)
		require.Len(t, *changelogs, 1)
		assert.Contains(t, (*changelogs)[0].Body, "Helm Chart: app")
		assert.Contains(t, (*changelogs)[0].Body, "oci://"+reg.host+"/charts/app:2.0.0")
	})

	t.Run("fallback describes the target without a found version", func(t *testing.T) {
		// The changelog runs on a fresh resource, so the found version is empty.
		changelogs := newChart("").Changelog("1.7.0", "2.0.0")
		require.NotNil(t, changelogs)
		require.Len(t, *changelogs, 1)
		assert.Contains(t, (*changelogs)[0].Body, "oci://"+reg.host+"/charts/app:2.0.0")
		assert.NotContains(t, (*changelogs)[0].Body, "app:1.7.0")
	})
}

func TestChangelogOCIBuildMetadataAndUnknownDate(t *testing.T) {
	reg := newOCITestRegistry(t)
	reg.pushChart(t, "1.5.0", nil)
	reg.pushChartAs(t, "1.6.0_build.1", "1.6.0+build.1",
		map[string]string{artifactHubChangesAnnotation: "- kind: fixed\n  description: build change\n"}, "2024-05-01T10:00:00Z")
	reg.pushChartAs(t, "1.7.0", "1.7.0", nil, "")

	chart, err := New(Spec{URL: "oci://" + reg.host + "/charts", Name: "app"})
	require.NoError(t, err)

	t.Run("tag with encoded build metadata", func(t *testing.T) {
		changelogs := chart.Changelog("1.5.0", "1.7.0")
		require.NotNil(t, changelogs)
		require.Len(t, *changelogs, 1)
		assert.Equal(t, "1.6.0+build.1", (*changelogs)[0].Title)
		assert.Contains(t, (*changelogs)[0].Body, "build change")
	})

	t.Run("unknown creation date is left out", func(t *testing.T) {
		changelogs := chart.Changelog("1.6.0+build.1", "1.7.0")
		require.NotNil(t, changelogs)
		require.Len(t, *changelogs, 1)
		assert.Empty(t, (*changelogs)[0].PublishedAt)
		assert.NotContains(t, (*changelogs)[0].Body, "0001-01-01")
		assert.NotContains(t, (*changelogs)[0].Body, "Version created")
	})
}

func TestChangelogOCIReviewFixes(t *testing.T) {
	reg := newOCITestRegistry(t)
	reg.pushChart(t, "1.5.0", nil)
	reg.pushChartAs(t, "1.6.0_build.1", "1.6.0+build.1",
		map[string]string{artifactHubChangesAnnotation: "- kind: fixed\n  description: build change\n"}, "2024-05-01T10:00:00Z")
	reg.pushChart(t, "1.7.0", nil)

	chart, err := New(Spec{URL: "oci://" + reg.host + "/charts", Name: "app"})
	require.NoError(t, err)

	t.Run("target given as a tag with encoded build metadata", func(t *testing.T) {
		changelogs := chart.Changelog("1.5.0", "1.6.0_build.1")
		require.NotNil(t, changelogs)
		require.Len(t, *changelogs, 1)
		assert.Equal(t, "1.6.0+build.1", (*changelogs)[0].Title)
		assert.Contains(t, (*changelogs)[0].Body, "build change")
	})

	t.Run("current version that isn't a version describes the target", func(t *testing.T) {
		for _, from := range []string{"", "latest", "~1.2"} {
			changelogs := chart.Changelog(from, "1.6.0_build.1")
			require.NotNil(t, changelogs, from)
			require.Len(t, *changelogs, 1, from)
			assert.Contains(t, (*changelogs)[0].Body, "app:1.6.0_build.1", from)
		}
	})

	t.Run("unknown target isn't described as another version", func(t *testing.T) {
		// Only 1.6.0+build.1 is in the range, and it isn't the target
		assert.Nil(t, chart.Changelog("1.6.0+build.1", "1.6.9"))
	})

	t.Run("registry requests are bound to the context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, _, err := chart.getOCIRepoIndex(ctx, "1.5.0", "1.7.0")
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestCapOCITags(t *testing.T) {
	from := semver.New(1, 0, 0, "", "")

	t.Run("keeps the newest and the current version", func(t *testing.T) {
		var candidates []ociTag
		for i := range ociChangelogMaxTags + 5 {
			v := semver.New(1, uint64(i), 0, "", "")
			candidates = append(candidates, ociTag{tag: v.String(), version: v})
		}

		capped, omitted := capOCITags(candidates, from, nil)
		require.Len(t, capped, ociChangelogMaxTags)
		assert.Equal(t, fmt.Sprintf("1.%d.0", ociChangelogMaxTags+4), capped[0].tag, "the newest version is kept")
		assert.Equal(t, "1.0.0", capped[len(capped)-1].tag, "the current version is kept")
		assert.Equal(t, 5, omitted)
	})

	t.Run("aliases of the current version share the budget", func(t *testing.T) {
		candidates := []ociTag{{tag: "1.0.0", version: from}}
		for i := range ociChangelogMaxTags {
			v, err := semver.NewVersion(fmt.Sprintf("1.0.0+build.%d", i))
			require.NoError(t, err)
			candidates = append(candidates, ociTag{tag: fmt.Sprintf("1.0.0_build.%d", i), version: v})
		}

		capped, _ := capOCITags(candidates, from, nil)
		assert.Len(t, capped, ociChangelogMaxTags)
		assert.Contains(t, tagsOf(capped), "1.0.0")
	})

	t.Run("the target is kept among equal versions", func(t *testing.T) {
		var candidates []ociTag
		for i := 1; i <= ociChangelogMaxTags+1; i++ {
			v, err := semver.NewVersion(fmt.Sprintf("2.0.0+build.%02d", i))
			require.NoError(t, err)
			candidates = append(candidates, ociTag{tag: fmt.Sprintf("2.0.0_build.%02d", i), version: v})
		}
		candidates = append(candidates, ociTag{tag: "1.0.0", version: from})
		target, err := semver.NewVersion(fmt.Sprintf("2.0.0+build.%02d", ociChangelogMaxTags+1))
		require.NoError(t, err)

		capped, _ := capOCITags(candidates, from, target)
		assert.Len(t, capped, ociChangelogMaxTags)
		assert.Contains(t, tagsOf(capped), fmt.Sprintf("2.0.0_build.%02d", ociChangelogMaxTags+1))
		assert.Contains(t, tagsOf(capped), "1.0.0")
	})

	t.Run("aliases of the target can't push out the current version", func(t *testing.T) {
		target := semver.New(2, 0, 0, "", "")
		var candidates []ociTag
		// Leading-zero spellings all parse to 2.0.0 and sort before 1.0.0
		for i := range ociChangelogMaxTags {
			candidates = append(candidates, ociTag{tag: fmt.Sprintf("%s2.0.0", strings.Repeat("0", i+1)), version: target})
		}
		candidates = append(candidates, ociTag{tag: "1.0.0", version: from})

		capped, _ := capOCITags(candidates, from, target)
		assert.Len(t, capped, ociChangelogMaxTags)
		assert.Contains(t, tagsOf(capped), "1.0.0")
	})

	t.Run("the exact target tag is preferred over its aliases", func(t *testing.T) {
		target := semver.New(2, 0, 0, "", "")
		var candidates []ociTag
		// The aliases sort first and the exact tag comes last in registry order
		for i := range ociChangelogMaxTags {
			candidates = append(candidates, ociTag{tag: fmt.Sprintf("%s2.0.0", strings.Repeat("0", i+1)), version: target})
		}
		candidates = append(candidates, ociTag{tag: "2.0.0", version: target}, ociTag{tag: "1.0.0", version: from})

		capped, _ := capOCITags(candidates, from, target)
		assert.Len(t, capped, ociChangelogMaxTags)
		assert.Contains(t, tagsOf(capped), "2.0.0")
		assert.Contains(t, tagsOf(capped), "1.0.0")
	})

	t.Run("dropped aliases of the current version aren't counted as omitted", func(t *testing.T) {
		target := semver.New(2, 0, 0, "", "")
		candidates := []ociTag{{tag: "2.0.0", version: target}, {tag: "1.0.0", version: from}}
		for i := range ociChangelogMaxTags {
			v, err := semver.NewVersion(fmt.Sprintf("1.0.0+build.%02d", i))
			require.NoError(t, err)
			candidates = append(candidates, ociTag{tag: fmt.Sprintf("1.0.0_build.%02d", i), version: v})
		}

		capped, omitted := capOCITags(candidates, from, target)
		assert.Len(t, capped, ociChangelogMaxTags)
		assert.Equal(t, 0, omitted)
	})
}

func TestWithOmittedNote(t *testing.T) {
	changelogs := result.Changelogs{{Title: "1.0.0", Body: "notes"}}

	assert.Len(t, *withOmittedNote(changelogs, 0, "1.0.0"), 1)

	noted := *withOmittedNote(changelogs, 3, "1.0.0")
	require.Len(t, noted, 2)
	assert.Equal(t, "Older versions", noted[1].Title)
	assert.Contains(t, noted[1].Body, "3 chart versions released after 1.0.0")
}

func tagsOf(tags []ociTag) []string {
	var out []string
	for _, tag := range tags {
		out = append(out, tag.tag)
	}
	return out
}

// pushChart pushes a Helm chart whose config, holding its Chart.yaml metadata, can be read
func (reg *ociTestRegistry) pushChart(t *testing.T, chartVersion string, annotations map[string]string) {
	t.Helper()
	reg.pushChartAs(t, chartVersion, chartVersion, annotations, "2024-05-01T10:00:00Z")
}

// pushChartAs pushes a Helm chart under a given tag, without a creation annotation when created is empty
func (reg *ociTestRegistry) pushChartAs(t *testing.T, tag, chartVersion string, annotations map[string]string, created string) {
	t.Helper()

	repository, err := name.NewRepository(reg.host + "/" + ociTestRepository)
	require.NoError(t, err)

	config, err := json.Marshal(helmchart.Metadata{
		Name:        "app",
		Version:     chartVersion,
		APIVersion:  "v2",
		Annotations: annotations,
	})
	require.NoError(t, err)

	configLayer := static.NewLayer(config, helmregistry.ConfigMediaType)
	require.NoError(t, remote.WriteLayer(repository, configLayer))
	configDigest, err := configLayer.Digest()
	require.NoError(t, err)

	chart := []byte("the chart " + chartVersion)
	chartDigest, chartSize, err := v1.SHA256(bytes.NewReader(chart))
	require.NoError(t, err)

	m := v1.Manifest{
		SchemaVersion: 2,
		MediaType:     types.OCIManifestSchema1,
		Config: v1.Descriptor{
			MediaType: helmregistry.ConfigMediaType,
			Digest:    configDigest,
			Size:      int64(len(config)),
		},
		Layers: []v1.Descriptor{{MediaType: helmregistry.ChartLayerMediaType, Digest: chartDigest, Size: chartSize}},
	}
	if created != "" {
		m.Annotations = map[string]string{ociCreatedAnnotation: created}
	}
	manifest, err := json.Marshal(m)
	require.NoError(t, err)

	require.NoError(t, remote.Put(repository.Tag(tag), chartManifest{manifest: manifest, mediaType: types.OCIManifestSchema1}))
}
