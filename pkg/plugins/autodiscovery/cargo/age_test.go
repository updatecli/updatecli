package cargo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

func boolPtr(b bool) *bool {
	return &b
}

// discoverSource returns the generated source of a dependency, from the manifests generated for rootDir.
func discoverSource(t *testing.T, spec Spec, rootDir, dependency string) string {
	t.Helper()

	c, err := New(spec, rootDir, "", "")
	require.NoError(t, err)
	c.cargoAvailable = true
	c.cargoUpgradeAvailable = false

	manifests, err := c.DiscoverManifests()
	require.NoError(t, err)

	for _, manifest := range manifests {
		if strings.Contains(string(manifest), "      package: '"+dependency+"'\n") {
			return string(manifest)
		}
	}

	t.Fatalf("no manifest generated for %q", dependency)
	return ""
}

func TestDiscoverManifestsWithAge(t *testing.T) {
	tests := []struct {
		name             string
		spec             Spec
		rootDir          string
		dependency       string
		expectedSnippets []string
		absentSnippets   []string
	}{
		{
			name:       "without age filter, nothing changes",
			spec:       Spec{},
			rootDir:    "testdata/simple_crate_lock",
			dependency: "rand",
			expectedSnippets: []string{
				"      versionfilter:\n        kind: 'semver'\n        pattern: '*'\n",
			},
			absentSnippets: []string{"\n      age:"},
		},
		{
			name:       "the age filter is propagated and the version Cargo.lock resolves bounds the source",
			spec:       Spec{Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}}},
			rootDir:    "testdata/simple_crate_lock",
			dependency: "rand",
			expectedSnippets: []string{
				"        pattern: '>=0.8.5'\n",
				"      age:\n        minimum: '7d'\n",
			},
		},
		{
			name:       "without Cargo.lock, the version in Cargo.toml bounds the source",
			spec:       Spec{Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d", Maximum: "1y"}}},
			rootDir:    "testdata/simple_crate",
			dependency: "rand",
			expectedSnippets: []string{
				"        pattern: '>=0.8.0'\n",
				"      age:\n        minimum: '7d'\n        maximum: '1y'\n",
			},
		},
		{
			name: "a semver pattern is bounded too",
			spec: Spec{
				Age:           age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}},
				VersionFilter: version.Filter{Kind: "semver", Pattern: "minor"},
			},
			rootDir:    "testdata/simple_crate_lock",
			dependency: "rand",
			expectedSnippets: []string{
				"        pattern: '>=0.8.5, 0.x'\n",
			},
		},
		{
			name: "allowdowngrade keeps the source unbounded",
			spec: Spec{
				Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}, AllowDowngrade: boolPtr(true)},
			},
			rootDir:    "testdata/simple_crate_lock",
			dependency: "rand",
			expectedSnippets: []string{
				"        pattern: '*'\n",
				"      age:\n        minimum: '7d'\n",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manifest := discoverSource(t, tt.spec, tt.rootDir, tt.dependency)

			for _, snippet := range tt.expectedSnippets {
				assert.Contains(t, manifest, snippet)
			}
			for _, snippet := range tt.absentSnippets {
				assert.NotContains(t, manifest, snippet)
			}
		})
	}
}

func TestNewWithInvalidAge(t *testing.T) {
	_, err := New(Spec{Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "a week"}}}, "testdata/simple_crate", "", "")
	assert.Error(t, err)
}

func TestGetLockedVersions(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "Cargo.lock")
	require.NoError(t, os.WriteFile(lockPath, []byte(`version = 4

[[package]]
name = "rand"
version = "0.8.5"

[[package]]
name = "syn"
version = "1.0.109"

[[package]]
name = "syn"
version = "2.0.90"

[[package]]
name = "test-crate"
version = "0.1.0"
`), 0o600))

	assert.Equal(t, map[string]string{
		"rand":       "0.8.5",
		"test-crate": "0.1.0",
	}, getLockedVersions(lockPath))

	assert.Nil(t, getLockedVersions(""))
	assert.Nil(t, getLockedVersions(filepath.Join(t.TempDir(), "missing.lock")))
}
