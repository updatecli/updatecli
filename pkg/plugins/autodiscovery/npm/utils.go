package npm

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/fswalk"

	"github.com/Masterminds/semver/v3"
)

const (
	PackageJsonFile         string = "package.json"
	latestVersionIdentifier string = "latest"
	npmIdentifier           string = "npm"
	// defaultMinimumReleaseAge defines how long a release must have been published before
	// Updatecli suggests it. It reduces the exposure to malicious package versions published
	// on the registry and removed shortly after.
	defaultMinimumReleaseAge string = "3d"
)

var (
	// semverRegex matches valid semantic versioning such as 1.0.0, 1.0, 1
	semverRegex = regexp.MustCompile(`\d+(\.\d+)?(\.\d+)?`)
)

// searchPackageJsonFiles looks, recursively, for every files named package.json from a root directory.
func searchPackageJsonFiles(rootDir string) ([]string, error) {

	foundFiles := []string{}

	log.Debugf("Looking for package.json files in %q", rootDir)

	err := fswalk.WalkDir(rootDir, func(path string, d fs.DirEntry) error {
		// Updatecli should ignore all package.json from the directory named "node_modules"
		// as they are automatically installed by npm
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}

		if d.Name() == PackageJsonFile {
			foundFiles = append(foundFiles, path)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return foundFiles, nil
}

// isVersionConstraintSupported checks if the version is a version constraint that should be handle by npm
// and not updatecli
// https://docs.npmjs.com/cli/v6/configuring-npm/package-json#dependencies
func isVersionConstraintSupported(packageName, packageVersion string) bool {
	// Ignore http urls paths dependencies
	// https://docs.npmjs.com/cli/v6/configuring-npm/package-json#git-urls-as-dependencies

	uriPrefixes := []string{
		"https://",
		"http://",
		"ftp://",
		"file://",
		"git://",
		"git+ssh://",
		"git+https://",
		"git+file://",
	}

	for _, uriPrefix := range uriPrefixes {
		if strings.HasPrefix(packageVersion, uriPrefix) {
			log.Debugf("Ignoring dependency %q. Updating uri type %q is not supported at this time. Feel free to reach out to suggest an update scenario", packageName, uriPrefix)
			return false
		}
	}

	// Ignore local paths dependencies
	// https://docs.npmjs.com/cli/v6/configuring-npm/package-json#local-paths
	for _, localPath := range []string{"../", "./", "~/", "/"} {
		if strings.HasPrefix(packageVersion, localPath) {
			log.Debugf("Ignoring dependency %q. Updating local path is not supported at this time. Feel free to reach out to suggest an update scenario", packageName)
			return false
		}
	}

	if packageVersion == "" || packageVersion == latestVersionIdentifier || packageVersion == "*" {
		log.Debugf("Ignoring dependency %q. It contains a version constraint %q handled by NPM", packageName, packageVersion)
		log.Debugln("You probably want to adopt a better versioning strategy")
		return true
	}

	_, err := semver.NewConstraint(packageVersion)
	if err != nil {
		log.Debugln(err)
		log.Debugf("Semantic versioning constraint %q not supported for package %q", packageVersion, packageName)
		return false
	}

	return true
}

// isVersionConstraintSpecified checks if the version is a version constraint that should be handle by npm
// and not updatecli
// https://docs.npmjs.com/cli/v6/configuring-npm/package-json#dependencies
func isVersionConstraintSpecified(packageName, packageVersion string) bool {
	// version set to an empty string is equivalent to *

	if packageVersion == "" || packageVersion == latestVersionIdentifier || packageVersion == "*" {
		log.Debugf("Ignoring dependency %q. It contains a version constraint %q handled by NPM", packageName, packageVersion)
		log.Debugln("You probably want to adopt a better versioning strategy")
		return true
	}

	// Check version start with
	for _, toIgnorePrefix := range []string{">", "<", "~", "^", "*"} {
		if strings.HasPrefix(packageVersion, toIgnorePrefix) {
			return true
		}
	}

	// Ignore http urls paths dependencies
	// https://docs.npmjs.com/cli/v6/configuring-npm/package-json#git-urls-as-dependencies
	for _, uriPrefix := range []string{"https://", "http://", "ftp://", "file://"} {
		if strings.HasPrefix(packageVersion, uriPrefix) {
			log.Debugf("Ignoring dependency %q. Updating URL is not supported at this time. Feel free to reach out to suggest an update scenario", packageName)
			return true
		}
	}

	// Ignore git urls paths dependencies
	// https://docs.npmjs.com/cli/v6/configuring-npm/package-json#git-urls-as-dependencies
	for _, gitPrefix := range []string{"git://", "git+ssh://", "git+https://", "git+file://"} {
		if strings.HasPrefix(packageVersion, gitPrefix) {
			log.Debugf("Ignoring dependency %q. Updating Git URL is not supported at this time. Feel free to reach out to suggest an update scenario", packageName)
			return true
		}
	}

	// Ignore local paths dependencies
	// https://docs.npmjs.com/cli/v6/configuring-npm/package-json#local-paths
	for _, localPath := range []string{"../", "./", "~/", "/"} {
		if strings.HasPrefix(packageVersion, localPath) {
			log.Debugf("Ignoring dependency %q. Updating local path is not supported at this time. Feel free to reach out to suggest an update scenario", packageName)
			return true
		}
	}

	_, err := semver.StrictNewVersion(packageVersion)
	if err != nil {
		log.Debugln(err)
		log.Debugf("None strict semantic version detected %s for package %q", packageVersion, packageName)
		return true
	}

	return false
}

// packageManagers remembers successful checks for one scan. A command can fail
// temporarily, for example when Corepack downloads the package manager.
type packageManagers struct {
	yarnInstalled       bool
	pnpmInstalled       bool
	npmVersionKnown     bool
	npmSupportsYarnLock bool
}

// checkNpm reports whether npm is available and whether it can update yarn.lock.
// We prefer npm 8 and later over Yarn as npm supports dry runs.
func (m *packageManagers) checkNpm() (installed, supportsYarnLock bool) {
	if m.npmVersionKnown {
		return true, m.npmSupportsYarnLock
	}

	output, err := exec.Command(npmIdentifier, "--version").Output()
	if err != nil {
		log.Debugf("running npm --version: %s", err)
		return false, false
	}

	currentVersion, err := semver.NewVersion(strings.TrimSuffix(string(output), "\n"))
	if err != nil {
		// npm can still update package-lock.json without a known version.
		log.Debugf("parsing npm version: %s", err)
		return true, false
	}

	c, err := semver.NewConstraint(">= 8.0.0")
	if err != nil {
		log.Debugln(err)
		return true, false
	}

	m.npmVersionKnown = true
	m.npmSupportsYarnLock = c.Check(currentVersion)
	return true, m.npmSupportsYarnLock
}

func (m *packageManagers) isYarnInstalled() bool {
	if !m.yarnInstalled {
		m.yarnInstalled = exec.Command("yarn", "--version").Run() == nil
	}
	return m.yarnInstalled
}

func (m *packageManagers) isPnpmInstalled() bool {
	if !m.pnpmInstalled {
		m.pnpmInstalled = exec.Command("pnpm", "--version").Run() == nil
	}
	return m.pnpmInstalled
}

func isLockFileDetected(lockfile string) bool {
	_, err := os.Stat(lockfile)
	return err == nil
}

// isExactVersion reports whether a package.json dependency version pins a single version.
// Only a strict semantic version counts, any other notation is left to the package manager.
func isExactVersion(version string) bool {
	_, err := semver.StrictNewVersion(version)
	return err == nil
}

// getTargetCommand returns the command updating the lock file of a dependency to the source version.
// An exact dependency version must stay exact, as package managers otherwise save the new version
// with their default range prefix, such as "^", which loosens the dependency.
func getTargetCommand(cmd, dependencyName string, exact bool) string {
	dryRunVariable := "$DRY_RUN"
	if runtime.GOOS == "windows" {
		dryRunVariable = "$env:DRY_RUN"
	}

	npmExactFlag := ""
	yarnExactFlag := ""
	if exact {
		npmExactFlag = " --save-exact"
		yarnExactFlag = " --exact"
	}

	switch cmd {
	case npmIdentifier:
		return fmt.Sprintf("npm install --package-lock-only%s --dry-run=%s %s@{{ source %q }}", npmExactFlag, dryRunVariable, dependencyName, npmIdentifier)
	case "yarn":
		log.Infof("In the current state, yarn package update do not support dry-run mode")
		return fmt.Sprintf("yarn add --mode update-lockfile%s %s@{{ source %q }}", yarnExactFlag, dependencyName, npmIdentifier)
	case "pnpm":
		log.Infof("In the current state, pnpm package update does not support dry-run mode")
		if exact {
			return fmt.Sprintf("pnpm add --lockfile-only --save-exact %s@{{ source %q }}", dependencyName, npmIdentifier)
		}
		// Since pnpm 11.28.0, "pnpm add" drops the range prefix; "pkg@^<version>" would resolve past the source version.
		return fmt.Sprintf("pnpm update --lockfile-only %s@{{ source %q }}", dependencyName, npmIdentifier)
	}

	return "false"
}

// convertSemverVersionConstraintToVersion tries to extract a valid semantic version from a version constraint
// If it fails to extract a valid semantic version, it returns an error
// If the version constraint is "latest", it returns an empty string and no error
// If the version constraint is a strict semantic version, it returns it as is
// If the version constraint is a valid semantic version constraint, it extracts the first valid semantic version from it
func convertSemverVersionConstraintToVersion(versionConstraint string) (string, error) {
	// If the version constraint is already a strict version, return it as is

	if versionConstraint == latestVersionIdentifier {
		return "", nil
	}

	if _, err := semver.NewConstraint(versionConstraint); err != nil {
		return "", fmt.Errorf("parsing version constraint %q: %s", versionConstraint, err)
	}

	match := semverRegex.FindString(versionConstraint)
	if match == "" {
		return "", fmt.Errorf("no valid version found in constraint: %s", versionConstraint)
	}

	version, err := semver.NewVersion(match)
	if err != nil {
		return "", fmt.Errorf("parsing version from constraint %q: %s", versionConstraint, err)
	}

	return version.String(), nil
}

// installedVersion returns the version installed for a package.json dependency: the one
// the lock file resolved, or the dependency version itself when exact and the lock file
// does not tell. It returns an empty string when neither is a version.
func installedVersion(name, constraint string, exact bool, locked lockedVersions) string {
	if installed := locked.version(name, constraint); isExactVersion(installed) {
		return installed
	}
	if exact {
		return constraint
	}
	return ""
}
