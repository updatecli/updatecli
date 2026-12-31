package terraform

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	terraformRegistry "github.com/updatecli/updatecli/pkg/plugins/resources/terraform/registry"
	"go.yaml.in/yaml/v4"
)

func TestDiscoverManifests(t *testing.T) {
	expectedAWS := `name: 'Bump Terraform provider hashicorp/aws version'
sources:
  latestVersion:
    name: 'Get latest version of the hashicorp/aws provider'
    kind: terraform/registry
    spec:
      type: provider
      namespace: hashicorp
      name: aws
      versionfilter:
        kind: 'semver'
        pattern: '>=5.9.0'
targets:
  terraformLockVersion:
    name: Bump hashicorp/aws to {{ source "latestVersion" }}
    kind: terraform/lock
    sourceid: latestVersion
    spec:
      file: '.terraform.lock.hcl'
      provider: 'hashicorp/aws'
      platforms:
        - linux_amd64
        - linux_arm64
        - darwin_amd64
        - darwin_arm64
`

	expectedCloudInit := `name: 'Bump Terraform provider hashicorp/cloudinit version'
sources:
  latestVersion:
    name: 'Get latest version of the hashicorp/cloudinit provider'
    kind: terraform/registry
    spec:
      type: provider
      namespace: hashicorp
      name: cloudinit
      versionfilter:
        kind: 'semver'
        pattern: '>=2.3.2'
targets:
  terraformLockVersion:
    name: Bump hashicorp/cloudinit to {{ source "latestVersion" }}
    kind: terraform/lock
    sourceid: latestVersion
    spec:
      file: '.terraform.lock.hcl'
      provider: 'hashicorp/cloudinit'
      platforms:
        - linux_amd64
        - linux_arm64
        - darwin_amd64
        - darwin_arm64
`
	testdata := []struct {
		name              string
		rootDir           string
		platforms         []string
		only              MatchingRules
		ignore            MatchingRules
		expectedPipelines []string
	}{
		{
			name:    "Terraform Version",
			rootDir: "testdata",
			platforms: []string{
				"linux_amd64",
				"linux_arm64",
				"darwin_amd64",
				"darwin_arm64",
			},
			expectedPipelines: []string{
				expectedAWS,
				expectedCloudInit,
			},
		},
		{
			name:    "Terraform Version - Only",
			rootDir: "testdata",
			platforms: []string{
				"linux_amd64",
				"linux_arm64",
				"darwin_amd64",
				"darwin_arm64",
			},
			only: MatchingRules{
				MatchingRule{
					Providers: map[string]string{
						"registry.terraform.io/hashicorp/aws": "",
					},
				},
			},
			expectedPipelines: []string{
				expectedAWS,
			},
		},
		{
			name:    "Terraform Version - Only",
			rootDir: "testdata",
			platforms: []string{
				"linux_amd64",
				"linux_arm64",
				"darwin_amd64",
				"darwin_arm64",
			},
			ignore: MatchingRules{
				MatchingRule{
					Providers: map[string]string{
						"registry.terraform.io/hashicorp/aws": "",
					},
				},
			},
			expectedPipelines: []string{
				expectedCloudInit,
			},
		},
		{
			name:    "Terraform Version - Only",
			rootDir: "testdata",
			platforms: []string{
				"linux_amd64",
				"linux_arm64",
				"darwin_amd64",
				"darwin_arm64",
			},
			only: MatchingRules{
				MatchingRule{
					Providers: map[string]string{
						"registry.terraform.io/hashicorp/aws":       ">6",
						"registry.terraform.io/hashicorp/cloudinit": ">=2",
					},
				},
			},
			expectedPipelines: []string{
				expectedCloudInit,
			},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			resource, err := New(
				Spec{
					Platforms: tt.platforms,
					Only:      tt.only,
					Ignore:    tt.ignore,
				}, tt.rootDir, "", "")
			require.NoError(t, err)

			bytePipelines, err := resource.DiscoverManifests()
			require.NoError(t, err)

			if len(bytePipelines) != len(tt.expectedPipelines) {
				t.Logf("%v pipeline detected but expecting %v", len(bytePipelines), len(tt.expectedPipelines))
				t.Fail()
				return
			}

			pipelines := []string{}
			for i := range bytePipelines {
				pipelines = append(pipelines, string(bytePipelines[i]))
			}

			sort.Strings(pipelines)
			sort.Strings(tt.expectedPipelines)

			assert.Equal(t, len(tt.expectedPipelines), len(pipelines))

			for i := range tt.expectedPipelines {
				assert.Equal(t, tt.expectedPipelines[i], pipelines[i])
			}
		})
	}
}

func TestDiscoverManifestsRegistryHostname(t *testing.T) {
	tests := []struct {
		name                   string
		providerAddress        string
		only                   MatchingRules
		ignore                 MatchingRules
		expectedHostname       string
		expectedManifestsCount int
	}{
		{
			name:                   "default registry continues to use the source default",
			providerAddress:        "registry.terraform.io/hashicorp/helm",
			expectedManifestsCount: 1,
		},
		{
			name:                   "non-default registry is included in the source spec",
			providerAddress:        "registry.opentofu.org/hashicorp/helm",
			expectedHostname:       "registry.opentofu.org",
			expectedManifestsCount: 1,
		},
		{
			name:            "non-default registry matches an only rule",
			providerAddress: "registry.opentofu.org/hashicorp/helm",
			only: MatchingRules{
				{Providers: map[string]string{"registry.opentofu.org/hashicorp/helm": ""}},
			},
			expectedHostname:       "registry.opentofu.org",
			expectedManifestsCount: 1,
		},
		{
			name:            "non-default registry matches an ignore rule",
			providerAddress: "registry.opentofu.org/hashicorp/helm",
			ignore: MatchingRules{
				{Providers: map[string]string{"registry.opentofu.org/hashicorp/helm": ""}},
			},
		},
		{
			name:            "non-default registry does not match an unrelated only rule",
			providerAddress: "registry.opentofu.org/hashicorp/helm",
			only: MatchingRules{
				{Providers: map[string]string{"registry.terraform.io/hashicorp/helm": ""}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootDir := t.TempDir()
			lockContent := fmt.Sprintf("provider %q {\n  version = \"3.1.1\"\n}\n", tt.providerAddress)
			require.NoError(t, os.WriteFile(
				filepath.Join(rootDir, TerraformLockFile),
				[]byte(lockContent),
				0o600,
			))

			crawler, err := New(Spec{
				Platforms: []string{"linux_amd64"},
				Only:      tt.only,
				Ignore:    tt.ignore,
			}, rootDir, "", "")
			require.NoError(t, err)

			manifests, err := crawler.DiscoverManifests()
			require.NoError(t, err)
			require.Len(t, manifests, tt.expectedManifestsCount)
			if tt.expectedManifestsCount == 0 {
				return
			}

			var manifest struct {
				Sources map[string]struct {
					Kind string                 `yaml:"kind"`
					Spec terraformRegistry.Spec `yaml:"spec"`
				} `yaml:"sources"`
			}
			require.NoError(t, yaml.Unmarshal(manifests[0], &manifest))
			require.Contains(t, manifest.Sources, "latestVersion")

			source := manifest.Sources["latestVersion"]
			assert.Equal(t, "terraform/registry", source.Kind)
			assert.Equal(t, terraformRegistry.TypeProvider, source.Spec.Type)
			assert.Equal(t, tt.expectedHostname, source.Spec.Hostname)
			assert.Equal(t, "hashicorp", source.Spec.Namespace)
			assert.Equal(t, "helm", source.Spec.Name)
			assert.Equal(t, "semver", source.Spec.VersionFilter.Kind)
			assert.Equal(t, ">=3.1.1", source.Spec.VersionFilter.Pattern)
		})
	}
}
