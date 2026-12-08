package cargo

import (
	"fmt"
	"path"

	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/cargo"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

/*
"cargo" defines the specification for the Cargo autodiscovery crawler.
It searches "Cargo.toml" files and generates manifests to update the crate dependencies they declare.
*/
type Spec struct {
	// "rootdir" defines the directory where the crawler starts searching for "Cargo.toml" files.
	//
	// default:
	//   the scm directory when "scmid" is set, otherwise the directory relative paths resolve from, by default the working directory.
	//
	// remark:
	//   * a relative path is resolved from the default directory.
	//   * an absolute path is used as is, instead of the scm directory.
	//
	RootDir string `yaml:",omitempty"`
	// "ignore" defines rules to exclude matching crates from the autodiscovery.
	//
	// remark:
	//   * a crate is ignored when it matches at least one rule.
	//
	Ignore MatchingRules `yaml:",omitempty"`
	// "only" defines rules to restrict the autodiscovery to matching crates.
	//
	// remark:
	//   * a crate is kept only when it matches at least one rule.
	//
	Only MatchingRules `yaml:",omitempty"`
	// "registries" defines the Cargo registries used by the generated manifests, keyed by registry name.
	//
	// remark:
	//   * the key is the name set in the "registry" key of a dependency in "Cargo.toml".
	//
	Registries map[string]cargo.Registry `yaml:",omitempty"`
	// "versionfilter" defines the version filter used by the generated manifests.
	//
	// default:
	//   kind "semver" with pattern "*", the latest version.
	//
	// remark:
	//   * with kind "semver", "pattern" accepts:
	//     * "prerelease": the latest prerelease of the current version.
	//     * "patch": patch updates only.
	//     * "minor": patch and minor updates.
	//     * "minoronly": minor updates only.
	//     * "major": patch, minor and major updates.
	//     * "majoronly": major updates only.
	//     * a version constraint, such as ">= 1.0.0".
	//   * with kind "regex", "pattern" accepts a regular expression.
	//   * with kind "semver" and a pattern other than "*", a dependency whose version is not a strict semantic version uses its declared version as the pattern.
	//   * more examples at https://www.updatecli.io/docs/core/versionfilter/
	//
	// example:
	//   ```
	//   versionfilter:
	//     kind: semver
	//     pattern: minor
	//   ```
	//
	VersionFilter version.Filter `yaml:",omitempty"`
	// "age" defines the minimum or maximum age of a release to be considered valid.
	//
	// remark:
	//   * it accepts a duration string, such as "24h", "7d", "3w" or "1y".
	//   * it is propagated to the generated cargopackage sources.
	//   * a release's age is the publication date the crates.io API reports. A registry index,
	//     such as one set with "registries", holds no dates, so the generated sources are skipped.
	//   * by default, the age filter doesn't make an update fall back to a version lower than
	//     the one Cargo.lock resolves, or the one in Cargo.toml without Cargo.lock. While every
	//     newer release is too recent, the update is skipped. Set "allowdowngrade" to true to
	//     fall back to the newest release old enough instead. Kinds other than "semver", such
	//     as "latest", can't exclude lower versions.
	//
	// example:
	//   ```
	//   age:
	//     minimum: 7d
	//   ```
	//
	Age age.AutodiscoverySpec `yaml:",omitempty"`
}

// Cargo struct holds all information needed to generate cargo manifest.
type Cargo struct {
	// spec defines the settings provided via an updatecli manifest
	spec Spec
	// rootdir defines the root directory from where looking for Helm Chart
	rootDir string
	//actionID hold the actionID used by the newly generated manifest
	actionID string
	// scmID hold the scmID used by the newly generated manifest
	scmID string
	// versionFilter holds the "valid" version.filter, that might be different from the user-specified filter (Spec.VersionFilter)
	versionFilter version.Filter
	// cargoAvailable tells if `cargo` is available
	cargoAvailable bool
	// cargoUpgradeAvailable tells if `cargo upgrade` (from cargo-edits) is available
	cargoUpgradeAvailable bool
	// lockFiles caches the versions resolved by each Cargo.lock file read, keyed by path
	lockFiles map[string]map[string][]string
}

// New return a new valid Cargo object.
func New(spec interface{}, rootDir, scmID, actionID string) (Cargo, error) {
	var s Spec

	err := mapstructure.Decode(spec, &s)
	if err != nil {
		return Cargo{}, err
	}

	// Validate ignore rules
	if err := s.Ignore.Validate(); err != nil {
		return Cargo{}, fmt.Errorf("invalid ignore spec: %w", err)
	}

	// Validate only rules
	if err := s.Only.Validate(); err != nil {
		return Cargo{}, fmt.Errorf("invalid only spec: %w", err)
	}

	if err := s.Age.Validate(); err != nil {
		return Cargo{}, fmt.Errorf("wrong age spec: %w", err)
	}

	dir := rootDir
	if path.IsAbs(s.RootDir) {
		if scmID != "" {
			log.Warningf("rootdir %q is an absolute path, scmID %q will be ignored", s.RootDir, scmID)
		}
		dir = s.RootDir
	}

	// Fallback to the current process path if not rootdir specified.
	if len(dir) == 0 {
		log.Errorln("no working directory defined")
		return Cargo{}, err
	}

	newFilter := s.VersionFilter
	if s.VersionFilter.IsZero() {
		log.Debugln("no versioning filtering specified, fallback to semantic versioning")
		// By default, golang versioning uses semantic versioning
		newFilter.Kind = version.SEMVERVERSIONKIND
		newFilter.Pattern = "*"
	}

	return Cargo{
		actionID:              actionID,
		spec:                  s,
		rootDir:               dir,
		scmID:                 scmID,
		versionFilter:         newFilter,
		cargoAvailable:        isCargoAvailable(),
		cargoUpgradeAvailable: isCargoUpgradeAvailable(),
		lockFiles:             map[string]map[string][]string{},
	}, nil

}

func (c Cargo) DiscoverManifests() ([][]byte, error) {
	log.Heading("Cargo")

	manifests, err := c.discoverCargoDependenciesManifests()
	if err != nil {
		return nil, err
	}

	return manifests, nil
}
