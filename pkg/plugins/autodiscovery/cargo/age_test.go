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

	assert.Equal(t, map[string][]string{
		"rand":       {"0.8.5"},
		"syn":        {"1.0.109", "2.0.90"},
		"test-crate": {"0.1.0"},
	}, getLockedVersions(lockPath))

	assert.Nil(t, getLockedVersions(""))
	assert.Nil(t, getLockedVersions(filepath.Join(t.TempDir(), "missing.lock")))
}

func TestRequirementLowerBound(t *testing.T) {
	tests := []struct {
		requirement   string
		expected      string
		expectedError bool
	}{
		{requirement: "0.8.5", expected: "0.8.5"},
		{requirement: "^0.8.5", expected: "0.8.5"},
		{requirement: "~1.2", expected: "1.2.0"},
		{requirement: "=1.2.3", expected: "1.2.3"},
		{requirement: "1.2", expected: "1.2.0"},
		{requirement: "1", expected: "1.0.0"},
		{requirement: ">=1.0, <2", expected: "1.0.0"},
		{requirement: "<2, >= 1.5", expected: "1.5.0"},
		{requirement: "^1.0.0-beta.1", expected: "1.0.0-beta.1"},
		{requirement: "<2", expectedError: true},
		{requirement: ">1.2", expected: "1.3.0"},
		{requirement: ">1", expected: "2.0.0"},
		{requirement: ">1.2.3", expectedError: true},
		{requirement: ">=1.2.5, >1.2", expected: "1.3.0"},
		{requirement: ">=1.3.0, >1.2", expected: "1.3.0"},
		{requirement: "1.*", expected: "1.0.0"},
		{requirement: "1.2.*", expected: "1.2.0"},
		{requirement: ">=1.0, >=1.5, <2", expected: "1.5.0"},
		{requirement: "^1.2, >=1.4", expected: "1.4.0"},
		{requirement: ">=1.4, ~1.2", expected: "1.4.0"},
		{requirement: ">=1.0, >1.5.0", expectedError: true},
		{requirement: ">=1.5, >1.5", expected: "1.6.0"},
		{requirement: ">=1.5.0, >1.5.0", expectedError: true},
		{requirement: ">=1.6, >1.5", expected: "1.6.0"},
		{requirement: "*", expectedError: true},
		{requirement: "^latest", expectedError: true},
		{requirement: "", expectedError: true},
	}

	for _, tt := range tests {
		t.Run(tt.requirement, func(t *testing.T) {
			got, err := requirementLowerBound(tt.requirement)
			if tt.expectedError {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestDiscoverManifestsWithAgeAndRequirements(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
rand = { version = "^0.8.5" }
serde = { version = ">=1.0, <2" }
itoa = { version = "<2" }
`), 0o600))

	spec := Spec{Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}}}

	assert.Contains(t, discoverSource(t, spec, rootDir, "rand"), "        pattern: '>=0.8.5'\n")
	assert.Contains(t, discoverSource(t, spec, rootDir, "serde"), "        pattern: '>=1.0.0'\n")

	// A requirement without a lower bound could let the update fall back, so it's skipped
	c, err := New(spec, rootDir, "", "")
	require.NoError(t, err)
	c.cargoAvailable = true
	manifests, err := c.DiscoverManifests()
	require.NoError(t, err)
	for _, manifest := range manifests {
		assert.NotContains(t, string(manifest), "      package: 'itoa'\n")
	}

	// allowdowngrade doesn't need a lower bound
	spec.Age.AllowDowngrade = boolPtr(true)
	assert.Contains(t, discoverSource(t, spec, rootDir, "itoa"), "        pattern: '*'\n")
}

func TestDiscoverManifestsWithAgeAndStaleLock(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
serde = "1.0.200"
rand = "0.8"
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.lock"), []byte(`version = 4

[[package]]
name = "rand"
version = "0.8.5"

[[package]]
name = "serde"
version = "1.0.190"
`), 0o600))

	spec := Spec{Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}}}

	// A requirement raised above a stale Cargo.lock bounds the update
	assert.Contains(t, discoverSource(t, spec, rootDir, "serde"), "        pattern: '>=1.0.200'\n")
	// Cargo.lock resolving above the requirement bounds the update
	assert.Contains(t, discoverSource(t, spec, rootDir, "rand"), "        pattern: '>=0.8.5'\n")
}

func TestDiscoverManifestsWithAgeAndRenamedDependency(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
my_rand = { package = "rand", version = "0.8" }
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.lock"), []byte(`version = 4

[[package]]
name = "my_rand"
version = "2.0.0"

[[package]]
name = "rand"
version = "0.8.5"
`), 0o600))

	spec := Spec{Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}}}

	// Cargo.lock lists a renamed dependency under its crate name
	assert.Contains(t, discoverSource(t, spec, rootDir, "rand"), "        pattern: '>=0.8.5'\n")
}

func TestDiscoverManifestsWithRenamedDependency(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
my_rand = { package = "rand", version = "0.8" }
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.lock"), []byte(`version = 4

[[package]]
name = "rand"
version = "0.8.5"
`), 0o600))

	// The registry and the cargo commands know the dependency by its crate name, while
	// Cargo.toml still knows it by its own name
	manifest := discoverSource(t, Spec{}, rootDir, "rand")
	assert.Contains(t, manifest, "cargo update $ARGS --manifest-path Cargo.toml rand@")
	assert.Contains(t, manifest, `key: 'get("dependencies").get("my_rand").version'`)
	assert.NotContains(t, manifest, "my_rand@")

	c, err := New(Spec{}, rootDir, "", "")
	require.NoError(t, err)
	c.cargoUpgradeAvailable = true
	manifests, err := c.DiscoverManifests()
	require.NoError(t, err)
	require.Len(t, manifests, 1)
	assert.Contains(t, string(manifests[0]), "--package rand@")
}

func TestDiscoverManifestsWithAgeBuildsPatternFromVersionInUse(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
serde = "1.2.3"
tokio = "2.0.0-rc.1"
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.lock"), []byte(`version = 4

[[package]]
name = "serde"
version = "1.4.0"
`), 0o600))

	ageSpec := age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}}

	// A patch pattern follows the version Cargo.lock resolves, so that it can match it
	patch := Spec{Age: ageSpec, VersionFilter: version.Filter{Kind: "semver", Pattern: "patch"}}
	assert.Contains(t, discoverSource(t, patch, rootDir, "serde"), "        pattern: '>=1.4.0, 1.4.x'\n")

	// A prerelease in use keeps accepting newer prereleases, as the release may not exist yet
	assert.Contains(t, discoverSource(t, Spec{Age: ageSpec}, rootDir, "tokio"), "        pattern: '>=2.0.0-rc.1'\n")
	assert.Contains(t, discoverSource(t, patch, rootDir, "tokio"), "        pattern: '>=2.0.0-rc.1, 2.0.x-0'\n")
}

func TestDiscoverManifestsWithCrateUsedUnderSeveralNames(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
rand = "0.8"
itoa = "1.0"

[dev-dependencies]
rand07 = { package = "rand", version = "0.7" }
`), 0o600))

	// discover returns the number of manifests generated, and whether one updates rand07
	discover := func(cargoUpgradeAvailable bool) (manifestCount int, rand07 bool) {
		c, err := New(Spec{}, rootDir, "", "")
		require.NoError(t, err)
		c.cargoUpgradeAvailable = cargoUpgradeAvailable
		manifests, err := c.DiscoverManifests()
		require.NoError(t, err)

		for _, manifest := range manifests {
			if strings.Contains(string(manifest), `get("rand07")`) {
				rand07 = true
			}
		}
		return len(manifests), rand07
	}

	// cargo upgrade would also change rand to the version of rand07, so rand07 is skipped
	count, rand07 := discover(true)
	assert.Equal(t, 2, count)
	assert.False(t, rand07)

	// A toml target only changes its own entry, so every entry is updated
	count, rand07 = discover(false)
	assert.Equal(t, 3, count)
	assert.True(t, rand07)
}

func TestLockedVersion(t *testing.T) {
	tests := []struct {
		name          string
		versions      []string
		requirement   string
		expected      string
		expectedError bool
	}{
		{name: "not locked", requirement: "2", expected: ""},
		{name: "locked once", versions: []string{"2.0.90"}, requirement: "2", expected: "2.0.90"},
		{name: "a bare requirement is a caret one", versions: []string{"1.0.109", "2.0.90"}, requirement: "2", expected: "2.0.90"},
		{name: "the older major", versions: []string{"1.0.109", "2.0.90"}, requirement: "1.0.100", expected: "1.0.109"},
		{name: "a range", versions: []string{"1.0.109", "2.0.90"}, requirement: ">=1.0, <2", expected: "1.0.109"},
		{name: "an exact requirement", versions: []string{"1.0.109", "2.0.90"}, requirement: "=2.0.90", expected: "2.0.90"},
		{name: "the highest accepted", versions: []string{"0.7.3", "1.0.109", "2.0.90"}, requirement: ">=1", expected: "2.0.90"},
		{name: "none accepted", versions: []string{"1.0.109", "2.0.90"}, requirement: "3", expectedError: true},
		{name: "a requirement that isn't one", versions: []string{"1.0.109", "2.0.90"}, requirement: "not-a-version", expectedError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := lockedVersion(tt.versions, tt.requirement)
			if tt.expectedError {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestDiscoverManifestsWithAgeAndCrateLockedSeveralTimes(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
syn = "2"
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.lock"), []byte(`version = 4

[[package]]
name = "syn"
version = "1.0.109"

[[package]]
name = "syn"
version = "2.0.50"
`), 0o600))

	spec := Spec{Age: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "7d"}}}

	// The version in use is the one the requirement accepts, not the requirement lower bound
	assert.Contains(t, discoverSource(t, spec, rootDir, "syn"), "        pattern: '>=2.0.50'\n")
}

func TestDiscoverManifestsWithCrateUsedUnderSeveralNamesInWorkspace(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[workspace]
resolver = "2"
members = ["a", "b"]
`), 0o600))
	for member, dependency := range map[string]string{
		"a": `rand07 = { package = "rand", version = "0.7" }`,
		"b": `rand = "0.8"`,
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(rootDir, member), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(rootDir, member, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "`+member+`"
version = "0.1.0"

[dependencies]
`+dependency+"\n"), 0o600))
	}

	c, err := New(Spec{}, rootDir, "", "")
	require.NoError(t, err)
	c.cargoUpgradeAvailable = true
	manifests, err := c.DiscoverManifests()
	require.NoError(t, err)

	// cargo upgrade would also change rand in member b to the version of rand07 in member a
	require.Len(t, manifests, 1)
	assert.Contains(t, string(manifests[0]), `get("rand")`)
}

func TestDiscoverManifestsRejectsInvalidCrateNames(t *testing.T) {
	rootDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "Cargo.toml"), []byte(`[package]
edition = "2024"
name = "test-crate"
version = "0.1.0"

[dependencies]
rand = "0.8"
renamed = { package = "rand?a=$(touch pwned)", version = "0.8" }
quoted = { package = "rand' injected: 'x", version = "0.8" }
"key$(touch pwned)" = "1.0"
`), 0o600))

	c, err := New(Spec{}, rootDir, "", "")
	require.NoError(t, err)
	c.cargoUpgradeAvailable = true
	manifests, err := c.DiscoverManifests()
	require.NoError(t, err)

	// The names go into shell commands and YAML strings, so only valid crate names are kept
	require.Len(t, manifests, 1)
	assert.Contains(t, string(manifests[0]), "      package: 'rand'\n")
	assert.NotContains(t, string(manifests[0]), "pwned")
	assert.NotContains(t, string(manifests[0]), "injected")
}
