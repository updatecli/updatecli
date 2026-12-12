package helm

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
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
	/*
		The server records the requests it serves, and answers an index holding the chart,
		so a changelog would be built if the chart information was looked up. A chart of an
		OCI registry must make it serve none, as such a registry hosts no index.
	*/
	var indexRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		indexRequests.Add(1)
		_, _ = w.Write([]byte("apiVersion: v1\nentries:\n  app:\n  - name: app\n    version: 1.6.0\n"))
	}))
	t.Cleanup(server.Close)

	chart, err := New(Spec{
		URL:  "oci://" + strings.TrimPrefix(server.URL, "http://") + "/charts",
		Name: "app",
	})
	require.NoError(t, err)

	// To speed up the process, we don't call the source to get the latest version
	chart.foundVersion.OriginalVersion = "1.6.0"

	assert.Nil(t, chart.Changelog("1.5.0", "1.6.0"))
	assert.Equal(t, int32(0), indexRequests.Load(), "no repository index must be requested for an OCI Helm chart")
}
