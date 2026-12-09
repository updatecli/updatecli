package dockerfile

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	"go.yaml.in/yaml/v4"
)

func TestDiscoverManifestsAge(t *testing.T) {
	allowDowngrade := true
	testdata := []struct {
		name        string
		age         age.AutodiscoverySpec
		wantPattern func(t *testing.T, pattern string)
	}{
		{
			name: "minimum age never downgrades",
			age:  age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}},
			wantPattern: func(t *testing.T, pattern string) {
				assert.Regexp(t, `^>=`, pattern)
			},
		},
		{
			name: "minimum age allowing a downgrade",
			age:  age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}, AllowDowngrade: &allowDowngrade},
			wantPattern: func(t *testing.T, pattern string) {
				assert.Equal(t, "*", pattern)
			},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			crawler, err := New(Spec{Age: tt.age}, "testdata/registryMappings", "", "")
			require.NoError(t, err)

			rawPipelines, err := crawler.DiscoverManifests()
			require.NoError(t, err)

			dockerimageSources := 0
			for _, rawPipeline := range rawPipelines {
				var manifest struct {
					Sources map[string]struct {
						Kind string
						Spec struct {
							Age           age.Spec
							VersionFilter struct {
								Pattern string
							}
						}
					}
				}
				require.NoError(t, yaml.Unmarshal(rawPipeline, &manifest))

				for _, source := range manifest.Sources {
					if source.Kind != "dockerimage" {
						continue
					}
					dockerimageSources++
					assert.Equal(t, tt.age.Spec, source.Spec.Age)
					tt.wantPattern(t, source.Spec.VersionFilter.Pattern)
				}
			}
			assert.NotZero(t, dockerimageSources)
		})
	}
}

func TestDiscoverManifestsAgeWithVersionFilter(t *testing.T) {
	crawler, err := New(Spec{
		Age:           age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}},
		VersionFilter: version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "minor"},
	}, "testdata/registryMappings", "", "")
	require.NoError(t, err)

	rawPipelines, err := crawler.DiscoverManifests()
	require.NoError(t, err)
	require.Len(t, rawPipelines, 1)
	assert.Contains(t, string(rawPipelines[0]), "pattern: '>=0.67.0, 0.x'")
}

func TestNewAgeWithLatestVersionFilter(t *testing.T) {
	_, err := New(Spec{
		Age:           age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}},
		VersionFilter: version.Filter{Kind: version.LATESTVERSIONKIND},
	}, "testdata/registryMappings", "", "")
	assert.Error(t, err)
}
