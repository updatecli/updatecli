package dockerimage

import (
	"bytes"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	"go.yaml.in/yaml/v4"
)

func TestAutodiscoveryVersionPattern(t *testing.T) {
	allowDowngrade := true
	minimum := age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}}
	semver := version.Filter{Kind: version.SEMVERVERSIONKIND, Pattern: "minor"}
	held := age.Spec{Maximum: "7d"}

	tests := []struct {
		name        string
		age         age.AutodiscoverySpec
		filter      version.Filter
		tag         string
		fallback    string
		wantPattern string
		wantAge     age.Spec
	}{
		{
			name:        "a semver pattern is bounded at the current tag",
			age:         minimum,
			filter:      semver,
			tag:         "1.5.3",
			wantPattern: ">=1.5.3, 1.x",
		},
		{
			name:        "a current tag that isn't semver falls back and holds the update",
			age:         minimum,
			filter:      semver,
			tag:         "1.2.3-",
			fallback:    "*",
			wantPattern: "*",
			wantAge:     held,
		},
		{
			name:        "the fallback is the crawler's",
			age:         minimum,
			filter:      semver,
			tag:         "1.2.3-",
			fallback:    "1.2.3-",
			wantPattern: "1.2.3-",
			wantAge:     held,
		},
		{
			name:        "a regex pattern can't be bounded",
			age:         minimum,
			filter:      version.Filter{Kind: version.REGEXVERSIONKIND, Pattern: `^\d`},
			tag:         "1.5.3",
			wantPattern: `^\d`,
			wantAge:     held,
		},
		{
			name:        "a regex/semver pattern is bounded at the extracted version",
			age:         minimum,
			filter:      version.Filter{Kind: version.REGEXSEMVERVERSIONKIND, Regex: `^(\d+\.\d+\.\d+)-alpine$`, Pattern: "*"},
			tag:         "1.5.3-alpine",
			wantPattern: ">=1.5.3",
		},
		{
			name:        "a regex/semver regex not matching the current tag holds the update",
			age:         minimum,
			filter:      version.Filter{Kind: version.REGEXSEMVERVERSIONKIND, Regex: `^(\d+\.\d+\.\d+)-alpine$`, Pattern: "*"},
			tag:         "latest",
			wantPattern: "*",
			wantAge:     held,
		},
		{
			name:        "a downgrade allowed never holds the update",
			age:         age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}, AllowDowngrade: &allowDowngrade},
			filter:      semver,
			tag:         "1.2.3-",
			fallback:    "*",
			wantPattern: "*",
		},
		{
			name:        "a maximum age only never holds the update",
			age:         age.AutodiscoverySpec{Spec: age.Spec{Maximum: "30d"}},
			filter:      version.Filter{Kind: version.REGEXVERSIONKIND, Pattern: `^\d`},
			tag:         "1.5.3",
			wantPattern: `^\d`,
		},
		{
			name:        "without an age filter, nothing changes",
			filter:      semver,
			tag:         "1.2.3-",
			fallback:    "*",
			wantPattern: "*",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pattern, currentTagAge := AutodiscoveryVersionPattern(tt.age, tt.filter, tt.tag, tt.fallback)
			assert.Equal(t, tt.wantPattern, pattern)
			assert.Equal(t, tt.wantAge, currentTagAge)
		})
	}
}

func TestAutodiscoveryManifestTemplate(t *testing.T) {
	tmpl, err := template.New("manifest").Parse(age.ManifestTemplate + AutodiscoveryManifestTemplate + "conditions:{{ template \"currenttagage\" . }}\n")
	require.NoError(t, err)

	render := func(condition CurrentTagAgeCondition) string {
		var manifest bytes.Buffer
		require.NoError(t, tmpl.Execute(&manifest, condition))
		return manifest.String()
	}

	assert.Equal(t, "conditions:\n", render(CurrentTagAgeCondition{ID: "nginx-currenttagage", Image: "nginx", Tag: "1.27.0"}))

	var manifest struct {
		Conditions map[string]struct {
			Kind               string
			DisableSourceInput bool
			FailWhen           bool
			Spec               struct {
				Image        string
				Tag          string
				Username     string
				Password     string
				Architecture string
				Age          age.Spec
			}
		}
	}
	require.NoError(t, yaml.Unmarshal([]byte(render(CurrentTagAgeCondition{
		ID:       "nginx-currenttagage",
		Image:    "nginx",
		Tag:      "1.27.0",
		Username: "user",
		Password: "secret",
		Age:      age.Spec{Maximum: "7d"},
	}.WithArchitecture("linux/arm64"))), &manifest))

	condition, ok := manifest.Conditions["nginx-currenttagage"]
	require.True(t, ok)
	assert.Equal(t, "dockerimage", condition.Kind)
	assert.True(t, condition.DisableSourceInput)
	assert.True(t, condition.FailWhen)
	assert.Equal(t, "nginx", condition.Spec.Image)
	assert.Equal(t, "1.27.0", condition.Spec.Tag)
	assert.Equal(t, "user", condition.Spec.Username)
	assert.Equal(t, "secret", condition.Spec.Password)
	assert.Equal(t, "linux/arm64", condition.Spec.Architecture)
	assert.Equal(t, age.Spec{Maximum: "7d"}, condition.Spec.Age)
}
