package cargo

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/fswalk"

	sv "github.com/Masterminds/semver/v3"
	"github.com/updatecli/updatecli/pkg/core/text"
	"github.com/updatecli/updatecli/pkg/plugins/utils/dasel"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

var (
	// crateNameRegex matches a valid crate or dependency name. The names read from Cargo.toml go
	// into the generated manifests, including shell commands, so any other name is rejected.
	crateNameRegex = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

func isCargoUpgradeAvailable() bool {
	return exec.Command("cargo", "upgrade", "--version").Run() == nil
}

func isCargoAvailable() bool {
	return exec.Command("cargo", "--version").Run() == nil
}

// findCargoFiles search, recursively, for every files named Cargo.toml from a root directory.
func findCargoFiles(rootDir string, validFiles []string) ([]string, error) {
	cargoFiles := []string{}

	err := fswalk.WalkDir(rootDir, func(path string, d fs.DirEntry) error {
		if d.IsDir() {
			return nil
		}

		for _, f := range validFiles {
			if d.Name() == f {
				cargoFiles = append(cargoFiles, path)
				return fs.SkipDir
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	log.Debugf("%d cargo files(s) found", len(cargoFiles))
	for _, foundFile := range cargoFiles {
		cargoFile := filepath.Base(filepath.Dir(foundFile))
		log.Debugf("    * %q", cargoFile)
	}
	return cargoFiles, nil
}

func getDependencies(fc *dasel.FileContent, dependencyType string) ([]crateDependency, error) {
	var dependencies []crateDependency
	packages, err := fc.MultipleQuery(fmt.Sprintf(".%s.-", dependencyType))
	if err != nil {
		return dependencies, err
	}
	for _, pkg := range packages {
		if !crateNameRegex.MatchString(pkg) {
			log.Debugf("skipping %s %q, as it isn't a valid dependency name", dependencyType, pkg)
			continue
		}

		cd := crateDependency{
			Name: pkg,
		}
		version, err := fc.DaselNode.Query(fmt.Sprintf(".%s.%s.version", dependencyType, pkg))
		if err != nil {
			// Cargo dependency has not been defined using a version
			// It could have been defined using a git repository
			if _, err := fc.DaselNode.Query(fmt.Sprintf(".%s.%s.git", dependencyType, pkg)); err == nil {
				// TODO: handle Git dependencies
				continue
			}
			// It could have been defined using a path to a local directory
			if _, err = fc.DaselNode.Query(fmt.Sprintf(".%s.%s.path", dependencyType, pkg)); err == nil {
				// TODO: Handle Path dependencies
				continue
			}

			version, err := fc.DaselNode.Query(fmt.Sprintf(".%s.%s", dependencyType, pkg))
			if err != nil {
				continue
			}
			// Ensure version is semver compliant
			v := version.String()
			if _, err = sv.NewVersion(v); err != nil {
				continue
			}
			cd.Version = v
			cd.Inlined = true
		} else {
			cd.Version = version.String()
		}
		if !cd.Inlined {
			if packageName, err := fc.DaselNode.Query(fmt.Sprintf(".%s.%s.package", dependencyType, pkg)); err == nil && packageName != nil {
				cd.Package = packageName.String()
				if !crateNameRegex.MatchString(cd.Package) {
					log.Debugf("skipping %s %q, as its package %q isn't a valid crate name", dependencyType, pkg, cd.Package)
					continue
				}
			}
		}
		registry, _ := fc.DaselNode.Query(fmt.Sprintf(".%s.%s.registry", dependencyType, pkg))
		if err == nil && registry != nil {
			cd.Registry = registry.String()
		}
		dependencies = append(dependencies, cd)
	}
	return dependencies, nil
}

func getCrateMetadata(rootDir string) (crateMetadata, error) {
	manifestPath := fmt.Sprintf("%s/Cargo.toml", rootDir)
	lockPath := fmt.Sprintf("%s/Cargo.lock", rootDir)
	if _, err := os.Stat(lockPath); err != nil {
		lockPath = ""
	}

	crate := crateMetadata{
		CargoFile:     manifestPath,
		CargoLockFile: lockPath,
	}

	tomlFile := dasel.FileContent{
		DataType:         "toml",
		FilePath:         manifestPath,
		ContentRetriever: &text.Text{},
	}

	err := tomlFile.Read(pathresolver.Resolver{})

	if err != nil {
		return crate, err
	}

	workspaceMembers := []crateMetadata{}
	if members, err := tomlFile.MultipleQuery("workspace.members.[*]"); err == nil {
		for _, member := range members {
			memberPath := fmt.Sprintf("%s/%s", rootDir, member)
			if matches, err := filepath.Glob(memberPath); err == nil {
				for _, match := range matches {
					if workspaceMember, err := getCrateMetadata(match); err == nil {
						workspaceMember.CargoLockFile = lockPath
						workspaceMembers = append(workspaceMembers, workspaceMember)
					}
				}
			}
		}
		if len(workspaceMembers) > 0 {
			crate.Workspace = true
		}
	}
	name, err := tomlFile.Query("package.name")

	if err != nil && !crate.Workspace {
		// No package, and no workspace members
		return crate, err
	} else {
		crate.Name = name
	}

	crate.WorkspaceMembers = workspaceMembers
	crate.Dependencies, _ = getDependencies(&tomlFile, "dependencies")
	crate.BuildDependencies, _ = getDependencies(&tomlFile, "build-dependencies")
	crate.DevDependencies, _ = getDependencies(&tomlFile, "dev-dependencies")
	crate.WorkspaceDependencies, _ = getDependencies(&tomlFile, "workspace.dependencies")
	crate.WorkspaceBuildDependencies, _ = getDependencies(&tomlFile, "workspace.build-dependencies")
	crate.WorkspaceDevDependencies, _ = getDependencies(&tomlFile, "workspace.dev-dependencies")

	log.Debugf("Crate: %q\n", name)
	log.Debugf("Dependencies")
	for _, value := range crate.Dependencies {
		log.Debugf("Name: %q\n", value.Name)
		log.Debugf("Registry: %q\n", value.Registry)
		log.Debugf("Version: %q\n", value.Version)
	}
	log.Debugf("Dev-Dependencies")
	for _, value := range crate.DevDependencies {
		log.Debugf("Name: %q\n", value.Name)
		log.Debugf("Registry: %q\n", value.Registry)
		log.Debugf("Version: %q\n", value.Version)
	}

	return crate, nil
}

// requirementLowerBound returns the lowest version a Cargo version requirement accepts, such as
// 0.8.5 for "^0.8.5", "~0.8.5", "=0.8.5" or "0.8.5", 1.0.0 for ">=1.0, <2" or "1.*", and 1.5.0 for
// ">=1.0, >=1.5". Partial versions, such as "1.2", are completed with zeros. As Cargo requires every
// comparator to hold, the highest lower bound wins. It returns an error for a requirement without
// an inclusive lower bound, such as "<2", ">1.2.3" or "*", or whose highest lower bound is
// exclusive, such as ">=1.0, >1.5.0", since the generated pattern can't express it. A partial
// exclusive bound is inclusive in disguise, so ">1.2" gives 1.3.0.
func requirementLowerBound(requirement string) (string, error) {
	var lowest, exclusive *sv.Version
	for _, comparator := range strings.Split(requirement, ",") {
		comparator = strings.TrimSpace(comparator)

		switch {
		case strings.HasPrefix(comparator, ">="):
			comparator = strings.TrimPrefix(comparator, ">=")
		case strings.HasPrefix(comparator, ">"):
			partial := trimWildcard(strings.TrimSpace(strings.TrimPrefix(comparator, ">")))
			bound, err := completeVersion(partial)
			if err != nil {
				return "", fmt.Errorf("version requirement %q: %w", requirement, err)
			}

			v := sv.MustParse(bound)
			// Cargo reads a partial exclusive bound as the next version of that precision,
			// so ">1" is ">=2.0.0" and ">1.2" is ">=1.3.0"
			switch strings.Count(partial, ".") {
			case 0:
				next := v.IncMajor()
				v = &next
			case 1:
				next := v.IncMinor()
				v = &next
			default:
				// A full exclusive bound can't be written as an inclusive one, so remember the highest
				if exclusive == nil || v.GreaterThan(exclusive) {
					exclusive = v
				}
				continue
			}

			if lowest == nil || v.GreaterThan(lowest) {
				lowest = v
			}
			continue
		case strings.HasPrefix(comparator, "<"):
			continue
		default:
			comparator = strings.TrimLeft(comparator, "^~=")
		}

		comparator = trimWildcard(strings.TrimSpace(comparator))
		if comparator == "" {
			continue
		}

		bound, err := completeVersion(comparator)
		if err != nil {
			return "", fmt.Errorf("version requirement %q: %w", requirement, err)
		}

		v := sv.MustParse(bound)
		if lowest == nil || v.GreaterThan(lowest) {
			lowest = v
		}
	}

	if lowest == nil {
		return "", fmt.Errorf("version requirement %q has no inclusive lower bound", requirement)
	}

	if exclusive != nil && !lowest.GreaterThan(exclusive) {
		return "", fmt.Errorf("version requirement %q has an exclusive lower bound above %s", requirement, lowest.Original())
	}

	return lowest.Original(), nil
}

// trimWildcard drops the wildcard parts of a version, so "1.*" becomes "1" and "1.2.x" becomes
// "1.2". A bare wildcard, such as "*", becomes "".
func trimWildcard(v string) string {
	parts := strings.Split(v, ".")
	for i, part := range parts {
		if part == "*" || part == "x" || part == "X" {
			return strings.Join(parts[:i], ".")
		}
	}
	return v
}

// completeVersion completes a partial version, such as "1" or "1.2", with zeros and returns it
// if it's then a valid semantic version.
func completeVersion(v string) (string, error) {
	core, suffix := v, ""
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		core, suffix = v[:i], v[i:]
	}

	switch strings.Count(core, ".") {
	case 0:
		core += ".0.0"
	case 1:
		core += ".0"
	}

	completed := core + suffix
	if _, err := sv.StrictNewVersion(completed); err != nil {
		return "", fmt.Errorf("%q isn't a version", v)
	}

	return completed, nil
}

func isStrictSemver(version string) bool {
	if _, err := sv.StrictNewVersion(version); err != nil {
		return false
	}
	return true
}

// isHigherVersion reports whether a is a higher version than b. A version that can't be parsed
// is never higher, and any version is higher than one that can't be parsed.
func isHigherVersion(a, b string) bool {
	va, err := sv.NewVersion(a)
	if err != nil {
		return false
	}
	vb, err := sv.NewVersion(b)
	if err != nil {
		return true
	}
	return va.GreaterThan(vb)
}

// lockedVersions returns the versions a Cargo.lock file resolves, see getLockedVersions.
// A lock file is only read once, as it's shared by the crates of a workspace.
func (c Cargo) lockedVersions(lockPath string) map[string][]string {
	if locked, found := c.lockFiles[lockPath]; found {
		return locked
	}

	locked := getLockedVersions(lockPath)
	if c.lockFiles != nil {
		c.lockFiles[lockPath] = locked
	}

	return locked
}

// getLockedVersions returns the versions Cargo.lock resolves for each crate, keyed by crate name.
// A crate may be resolved to several versions, such as syn 1 and syn 2 by different dependents.
func getLockedVersions(lockPath string) map[string][]string {
	if lockPath == "" {
		return nil
	}

	var lock struct {
		Package []struct {
			Name    string `toml:"name"`
			Version string `toml:"version"`
		} `toml:"package"`
	}

	if _, err := toml.DecodeFile(lockPath, &lock); err != nil {
		log.Debugf("ignoring Cargo lock file %q: %s", lockPath, err)
		return nil
	}

	locked := map[string][]string{}
	for _, p := range lock.Package {
		if !slices.Contains(locked[p.Name], p.Version) {
			locked[p.Name] = append(locked[p.Name], p.Version)
		}
	}

	return locked
}

// lockedVersion returns the version Cargo.lock resolves for a dependency, among the versions
// it resolves for its crate, or "" when it resolves none. When the crate is locked at several
// versions, it's the highest one the dependency's requirement accepts. It returns an error when
// it can't tell which one the dependency uses.
func lockedVersion(versions []string, requirement string) (string, error) {
	switch len(versions) {
	case 0:
		return "", nil
	case 1:
		return versions[0], nil
	}

	constraint, err := cargoRequirementConstraint(requirement)
	if err != nil {
		return "", fmt.Errorf("several versions are locked (%s) and the version requirement can't tell them apart: %w",
			strings.Join(versions, ", "), err)
	}

	var highest *sv.Version
	for _, v := range versions {
		parsed, err := sv.NewVersion(v)
		if err != nil || !constraint.Check(parsed) {
			continue
		}
		if highest == nil || parsed.GreaterThan(highest) {
			highest = parsed
		}
	}

	if highest == nil {
		return "", fmt.Errorf("several versions are locked (%s), none accepted by the version requirement %q",
			strings.Join(versions, ", "), requirement)
	}

	return highest.Original(), nil
}

// cargoRequirementConstraint returns the semver constraint of a Cargo version requirement.
// Cargo reads a bare version, such as "1.2.3", as a caret requirement, "^1.2.3", while a
// semver constraint reads it as an exact one, so a caret is added to it.
func cargoRequirementConstraint(requirement string) (*sv.Constraints, error) {
	var comparators []string
	for _, comparator := range strings.Split(requirement, ",") {
		comparator = strings.TrimSpace(comparator)
		if comparator == "" {
			continue
		}
		if comparator[0] >= '0' && comparator[0] <= '9' {
			comparator = "^" + comparator
		}
		comparators = append(comparators, comparator)
	}

	return sv.NewConstraint(strings.Join(comparators, ", "))
}
