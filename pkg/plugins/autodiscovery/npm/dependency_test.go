package npm

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/vulnerability"
	"go.yaml.in/yaml/v4"
)

func stubPackageManagers(t *testing.T, script string, commands ...string) string {
	t.Helper()
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("sh not available")
	}

	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for _, cmd := range commands {
		require.NoError(t, os.WriteFile(filepath.Join(bin, cmd), []byte("#!/bin/sh\n"+script), 0o700)) //nolint:gosec // test helper script
	}
	return bin
}

func TestDiscoverManifestsChecksPackageManagersOncePerScan(t *testing.T) {
	bin := stubPackageManagers(t, `echo "$@" >> "$0.log"
echo "$NPM_VERSION"
`, "npm", "yarn")

	n := Npm{rootDir: t.TempDir()}
	projects := []string{"app", "lib"}
	for _, project := range projects {
		require.NoError(t, os.CopyFS(filepath.Join(n.rootDir, project), os.DirFS("testdata/nolockfile")))
	}
	manifests, err := n.DiscoverManifests()
	require.NoError(t, err)
	require.Len(t, manifests, len(projects))
	assert.NoFileExists(t, filepath.Join(bin, "npm.log"))

	for _, project := range projects {
		require.NoError(t, os.WriteFile(filepath.Join(n.rootDir, project, "yarn.lock"), nil, 0o600))
	}
	for _, tt := range []struct{ version, command string }{
		{"7.0.0", "yarn add --mode update-lockfile --exact"},
		{"8.0.0", "npm install --package-lock-only --save-exact --dry-run=$DRY_RUN"},
	} {
		t.Setenv("NPM_VERSION", tt.version)
		manifests, err := n.DiscoverManifests()
		require.NoError(t, err)
		require.Len(t, manifests, len(projects))
		for _, manifest := range manifests {
			assert.Contains(t, string(manifest), "  yarn.lock:")
			assert.Contains(t, string(manifest), tt.command)
		}
	}

	for _, cmd := range []string{"npm", "yarn"} {
		probes, err := os.ReadFile(filepath.Join(bin, cmd+".log"))
		require.NoError(t, err)
		assert.Equal(t, "--version\n--version\n", string(probes), cmd)
	}
}

// A failed npm check at the workspace root must not skip security updates for its members.
func TestDiscoverManifestsRetriesNpm(t *testing.T) {
	stubPackageManagers(t, `if [ ! -f "$0.checked" ]; then
    : > "$0.checked"
    exit 1
fi
echo 8.0.0
`, "npm")

	manifests := discoverManifests(t, Spec{Vulnerability: &vulnerability.Spec{}}, "testdata/npmworkspace")
	require.Len(t, manifests, 1)
	assert.Contains(t, manifests[0], "kind: 'vulnerability/osv'")
	assert.Contains(t, manifests[0], "version: '1.2.6'")
}

// TestRoutineVersionFilterLockOutOfSync checks that a locked version the package.json constraint
// doesn't accept, such as after editing package.json without updating the lock file, doesn't
// bound the constraint, which would leave no version to match.
func TestRoutineVersionFilterLockOutOfSync(t *testing.T) {
	locked := lockedVersions{byName: map[string]string{"axios": "1.3.0"}}

	n := Npm{ageFilter: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "3d"}}}
	_, pattern, _ := n.routineVersionFilter("axios", "~1.2.0", "package.json", true, locked)
	assert.Equal(t, "~1.2.0", pattern)
}

func TestRoutineVersionFilterLowerBound(t *testing.T) {
	locked := lockedVersions{byName: map[string]string{"axios": "1.2.6"}}

	tests := []struct {
		name                    string
		dependencyVersion       string
		isVersionConstraint     bool
		ignoreVersionConstraint bool
		allowDowngrade          bool
		want                    string
	}{
		{
			name:                "range bounded at the locked version",
			dependencyVersion:   "^1.0.0",
			isVersionConstraint: true,
			want:                ">=1.2.6, ^1.0.0",
		},
		{
			name:                "range kept as is when a downgrade is allowed",
			dependencyVersion:   "^1.0.0",
			isVersionConstraint: true,
			allowDowngrade:      true,
			want:                "^1.0.0",
		},
		{
			name:                    "ignored range bounded at the locked version",
			dependencyVersion:       "^1.0.0",
			isVersionConstraint:     true,
			ignoreVersionConstraint: true,
			want:                    ">=1.2.6",
		},
		{
			name:                    "ignored range accepts any version when a downgrade is allowed",
			dependencyVersion:       "^1.0.0",
			isVersionConstraint:     true,
			ignoreVersionConstraint: true,
			allowDowngrade:          true,
			want:                    "*",
		},
		{
			name:              "exact version bounded at itself",
			dependencyVersion: "1.2.6",
			want:              ">=1.2.6",
		},
		{
			name:              "exact version accepts any version when a downgrade is allowed",
			dependencyVersion: "1.2.6",
			allowDowngrade:    true,
			want:              "*",
		},
		{
			name:              "exact prerelease keeps accepting prereleases when a downgrade is allowed",
			dependencyVersion: "2.0.0-rc.2",
			allowDowngrade:    true,
			want:              ">=0.0.0-0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := Npm{ignoreVersionConstraint: tt.ignoreVersionConstraint, ageFilter: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "3d"}, AllowDowngrade: &tt.allowDowngrade}}

			kind, pattern, _ := n.routineVersionFilter("axios", tt.dependencyVersion, "package.json", tt.isVersionConstraint, locked)
			assert.Equal(t, "semver", kind)
			assert.Equal(t, tt.want, pattern)
		})
	}
}

// TestRoutineVersionFilterLockedPrerelease checks that a prerelease in the lock file bounds a
// range without making it accept prereleases.
func TestRoutineVersionFilterLockedPrerelease(t *testing.T) {
	locked := lockedVersions{byName: map[string]string{"axios": "1.5.0-beta.1"}}

	tests := []struct {
		name                    string
		ignoreVersionConstraint bool
		want                    string
	}{
		{
			name: "range bounded at the release of the locked prerelease",
			want: ">=1.5.0, ^1.2.0",
		},
		{
			name:                    "ignored range bounded at the release of the locked prerelease",
			ignoreVersionConstraint: true,
			want:                    ">=1.5.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := Npm{ignoreVersionConstraint: tt.ignoreVersionConstraint, ageFilter: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "3d"}}}

			kind, pattern, _ := n.routineVersionFilter("axios", "^1.2.0", "package.json", true, locked)
			assert.Equal(t, "semver", kind)
			assert.Equal(t, tt.want, pattern)
		})
	}
}

// TestRoutineVersionFilterWithoutAge checks that without an age filter, such as with "age: {}",
// nothing holds back the newest versions, so the patterns are left as they were.
func TestRoutineVersionFilterWithoutAge(t *testing.T) {
	locked := lockedVersions{byName: map[string]string{"axios": "1.2.6"}}
	n := Npm{}

	_, pattern, _ := n.routineVersionFilter("axios", "^1.0.0", "package.json", true, locked)
	assert.Equal(t, "^1.0.0", pattern)

	n.ignoreVersionConstraint = true
	_, pattern, _ = n.routineVersionFilter("axios", "^1.0.0", "package.json", true, locked)
	assert.Equal(t, "*", pattern)
}

// TestRoutineVersionFilterPrereleaseRange checks that a prerelease locked within a range only
// accepting prereleases of a release, which rejects that release, still bounds the range.
func TestRoutineVersionFilterPrereleaseRange(t *testing.T) {
	locked := lockedVersions{byName: map[string]string{"axios": "1.5.0-beta.2"}}

	n := Npm{ageFilter: age.AutodiscoverySpec{Spec: age.Spec{Minimum: "3d"}}}
	_, pattern, _ := n.routineVersionFilter("axios", ">=1.5.0-beta.1 <1.5.0", "package.json", true, locked)
	assert.Equal(t, ">=1.5.0-beta.2, >=1.5.0-beta.1 <1.5.0", pattern)
}

func TestSatisfiesConstraint(t *testing.T) {
	tests := []struct {
		constraint string
		version    string
		want       bool
	}{
		{constraint: "^1.2.0", version: "1.5.0", want: true},
		// A range without prerelease is compared to the release of a prerelease
		{constraint: "^1.2.0", version: "1.5.0-beta.1", want: true},
		{constraint: ">=1.5.0-beta.1 <1.5.0", version: "1.5.0-beta.2", want: true},
		{constraint: "~1.2.0", version: "1.3.0", want: false},
		{constraint: "^1.2.0", version: "next", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.constraint+" "+tt.version, func(t *testing.T) {
			assert.Equal(t, tt.want, satisfiesConstraint(tt.constraint, tt.version))
		})
	}
}

// TestLockFileTargetsCurrentVersion ensures each lock file target reports the version its own
// lock file holds, and a security update the version it scanned.
func TestLockFileTargetsCurrentVersion(t *testing.T) {
	stubPackageManagers(t, "echo 11.0.0\n", "npm", "yarn", "pnpm")

	const (
		npmLock  = `{"lockfileVersion": 3, "packages": {"node_modules/axios": {"version": "1.2.6"}}}`
		yarnLock = "axios@^1.0.0, axios@1.2.0:\n  version \"1.5.0\"\n"
		pnpmLock = "importers:\n  .:\n    dependencies:\n      axios:\n        version: 1.4.0\n"
	)

	tests := []struct {
		name       string
		constraint string
		npmLock    string
		spec       Spec
		wantNPM    string
		wantYarn   string
		wantPnpm   string
	}{
		{name: "constraint", constraint: "^1.0.0", npmLock: npmLock, wantNPM: "1.2.6", wantYarn: "1.5.0", wantPnpm: "1.4.0"},
		{name: "malformed package-lock.json", constraint: "^1.0.0", npmLock: "{", wantNPM: "", wantYarn: "1.5.0", wantPnpm: "1.4.0"},
		{name: "exact version", constraint: "1.2.0", npmLock: npmLock, wantNPM: "1.2.6", wantYarn: "1.5.0", wantPnpm: "1.4.0"},
		{
			name: "security update of an exact version", constraint: "1.2.0", npmLock: npmLock,
			spec: Spec{Vulnerability: &vulnerability.Spec{}}, wantNPM: "1.2.0", wantYarn: "1.2.0", wantPnpm: "1.2.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range map[string]string{
				"package.json":      `{"dependencies": {"axios": "` + tt.constraint + `"}}`,
				"package-lock.json": tt.npmLock,
				"yarn.lock":         yarnLock,
				"pnpm-lock.yaml":    pnpmLock,
			} {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
			}

			pipelines := discoverManifests(t, tt.spec, dir)
			require.Len(t, pipelines, 1)

			var manifest struct {
				Targets map[string]struct {
					Spec struct {
						CurrentInformation string `yaml:"currentinformation"`
						NewInformation     string `yaml:"newinformation"`
					} `yaml:"spec"`
				} `yaml:"targets"`
			}
			require.NoError(t, yaml.Unmarshal([]byte(pipelines[0]), &manifest), pipelines[0])
			require.Len(t, manifest.Targets, 3)

			assert.Equal(t, tt.wantNPM, manifest.Targets["package-lock.json"].Spec.CurrentInformation)
			assert.Equal(t, tt.wantYarn, manifest.Targets["yarn.lock"].Spec.CurrentInformation)
			assert.Equal(t, tt.wantPnpm, manifest.Targets["pnpm-lock.yaml"].Spec.CurrentInformation)
			for name, target := range manifest.Targets {
				assert.Equal(t, `{{ source "npm" }}`, target.Spec.NewInformation, name)
			}
		})
	}
}
