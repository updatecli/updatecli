package dockercompose

import (
	"strings"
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
			crawler, err := New(Spec{Age: tt.age}, "testdata-registry-mappings", "", "")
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

// TestDiscoverManifestsAgeCurrentTagCondition checks that an update whose version filter can't reject
// the tags lower than the current one waits for the current tag to reach the minimum age.
func TestDiscoverManifestsAgeCurrentTagCondition(t *testing.T) {
	regex := version.Filter{Kind: version.REGEXVERSIONKIND, Pattern: ".*"}
	semver := version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "*"}

	testdata := []struct {
		name           string
		filter         version.Filter
		allowDowngrade bool
		wantCondition  bool
	}{
		{name: "a regex pattern can't reject lower tags", filter: regex, wantCondition: true},
		{name: "a downgrade is allowed", filter: regex, allowDowngrade: true},
		{name: "a semver pattern rejects lower tags", filter: semver},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			spec := Spec{
				Age:           age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}, AllowDowngrade: &tt.allowDowngrade},
				VersionFilter: tt.filter,
			}
			crawler, err := New(spec, "testdata-registry-mappings", "", "")
			require.NoError(t, err)

			rawPipelines, err := crawler.DiscoverManifests()
			require.NoError(t, err)
			require.NotEmpty(t, rawPipelines)

			held := 0
			for _, rawPipeline := range rawPipelines {
				var manifest struct {
					Sources map[string]struct {
						Kind string
						Spec struct {
							Architecture string
						}
					}
					Conditions map[string]struct {
						Kind               string
						DisableSourceInput bool
						FailWhen           bool
						Spec               struct {
							Tag          string
							Architecture string
							Age          age.Spec
						}
					}
				}
				require.NoError(t, yaml.Unmarshal(rawPipeline, &manifest))

				found := 0
				for id, condition := range manifest.Conditions {
					if !strings.HasSuffix(id, "currenttagage") {
						continue
					}
					found++
					assert.Equal(t, "dockerimage", condition.Kind)
					assert.True(t, condition.DisableSourceInput)
					assert.True(t, condition.FailWhen)
					assert.NotEmpty(t, condition.Spec.Tag)
					assert.Equal(t, age.Spec{Maximum: "7d"}, condition.Spec.Age)
				}

				// A digest update of a tag such as "latest" isn't held back
				tagSource := false
				architecture := ""
				for _, source := range manifest.Sources {
					if source.Kind == "dockerimage" {
						tagSource = true
						architecture = source.Spec.Architecture
					}
				}
				for id, condition := range manifest.Conditions {
					if strings.HasSuffix(id, "currenttagage") {
						assert.Equal(t, architecture, condition.Spec.Architecture, "the condition dates the platform the source dates")
					}
				}

				held += found
				if tt.wantCondition && tagSource {
					assert.Equal(t, 1, found, string(rawPipeline))
				} else {
					assert.Zero(t, found, string(rawPipeline))
				}
			}

			if tt.wantCondition {
				assert.NotZero(t, held)
			}
		})
	}
}

// TestDiscoverManifestsAgeCurrentTagConditionPlatform checks that the condition holding back an
// update dates the current tag for the platform of the service, as the source does.
func TestDiscoverManifestsAgeCurrentTagConditionPlatform(t *testing.T) {
	crawler, err := New(Spec{
		Age:           age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}},
		VersionFilter: version.Filter{Kind: version.REGEXVERSIONKIND, Pattern: ".*"},
	}, "testdata", "", "")
	require.NoError(t, err)

	rawPipelines, err := crawler.DiscoverManifests()
	require.NoError(t, err)

	withPlatform := 0
	for _, rawPipeline := range rawPipelines {
		var manifest struct {
			Sources map[string]struct {
				Kind string
				Spec struct {
					Architecture string
				}
			}
			Conditions map[string]struct {
				Spec struct {
					Architecture string
				}
			}
		}
		require.NoError(t, yaml.Unmarshal(rawPipeline, &manifest))

		for _, source := range manifest.Sources {
			if source.Kind != "dockerimage" || source.Spec.Architecture == "" {
				continue
			}
			withPlatform++
			for id, condition := range manifest.Conditions {
				if strings.HasSuffix(id, "currenttagage") {
					assert.Equal(t, source.Spec.Architecture, condition.Spec.Architecture)
				}
			}
		}
	}
	assert.NotZero(t, withPlatform)
}
