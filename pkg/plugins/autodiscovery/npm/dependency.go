package npm

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/Masterminds/semver/v3"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	"github.com/updatecli/updatecli/pkg/plugins/utils/vulnerability"
)

type lockFileSupport struct {
	yarn bool
	pnpm bool
	npm  bool
}

// detectLockFileSupport reports which lock files to update and whether to skip
// the package.json because a required command couldn't be run.
func (m *packageManagers) detectLockFileSupport(dir string) (lockFileSupport, bool) {
	var support lockFileSupport

	if isLockFileDetected(filepath.Join(dir, "yarn.lock")) {
		if !m.isYarnInstalled() {
			log.Warning("skipping, Yarn lock file detected but Updatecli couldn't detect the yarn command to update it in case of a package.json update")
			return support, true
		}
		support.yarn = true
	}

	if isLockFileDetected(filepath.Join(dir, "pnpm-lock.yaml")) {
		if !m.isPnpmInstalled() {
			log.Warning("skipping, Pnpm lock file detected but Updatecli couldn't detect the pnpm command to update it in case of a package.json update")
			return support, true
		}
		support.pnpm = true
	}

	if isLockFileDetected(filepath.Join(dir, "package-lock.json")) {
		if installed, _ := m.checkNpm(); !installed {
			log.Warning("skipping, NPM lock file detected but Updatecli couldn't detect the npm command to update it in case of a package.json update")
			return support, true
		}
		support.npm = true
	}

	return support, false
}

// reportUnresolvedDependencies warns about the dependencies of a package.json skipped for lack of an
// installed version, so a scan examining nothing can't be mistaken for one finding nothing.
func (n Npm) reportUnresolvedDependencies(dependencies []string, packageJson string, locked lockedVersions) {
	if len(dependencies) == 0 {
		return
	}

	sort.Strings(dependencies)
	skipped := strings.Join(dependencies, ", ")

	if locked.lockFile == "" {
		log.Warningf("no lock file found for %q, skipping its dependencies using a version constraint: %s", packageJson, skipped)
		return
	}

	lockFile, err := filepath.Rel(n.rootDir, locked.lockFile)
	if err != nil {
		lockFile = locked.lockFile
	}

	log.Warningf("no version resolved in %q for some dependencies of %q, skipping: %s", lockFile, packageJson, skipped)
}

// lockFileLocation returns the directory of the lock file of a project, and the path to it from the project directory
// where the package manager command runs, such as "../../" for a workspace project whose lock file is at the root.
// The package manager updates the workspace lock file along with the project package.json.
// Without a lock file resolved, the lock file is looked up next to the package.json.
func lockFileLocation(projectDir string, locked lockedVersions) (string, string) {
	if locked.lockFile == "" {
		return projectDir, ""
	}

	lockDir := filepath.Dir(locked.lockFile)
	relativeLockDir, err := filepath.Rel(projectDir, lockDir)
	if err != nil || relativeLockDir == "." {
		return lockDir, ""
	}

	return lockDir, filepath.ToSlash(relativeLockDir) + "/"
}

func (n Npm) discoverDependencyManifests() ([][]byte, error) {

	var manifests [][]byte

	searchFromDir := n.rootDir
	// If the spec.RootDir is an absolute path, then it as already been set
	// correctly in the New function.
	if n.spec.RootDir != "" && !path.IsAbs(n.spec.RootDir) {
		searchFromDir = filepath.Join(n.rootDir, n.spec.RootDir)
	}

	foundFiles, err := searchPackageJsonFiles(searchFromDir)
	if err != nil {
		return nil, err
	}

	tmpl, err := template.New("manifest").Parse(age.ManifestTemplate + vulnerability.ManifestTemplate + manifestTemplate)
	if err != nil {
		return nil, err
	}

	var managers packageManagers

	for _, foundFile := range foundFiles {

		log.Debugf("parsing file %q", foundFile)

		relativeFoundFile, err := filepath.Rel(n.rootDir, foundFile)
		if err != nil {
			// Let's try the next pom.xml if one fail
			log.Debugln(err)
			continue
		}

		locked, lockErr := loadLockedVersions(filepath.Dir(foundFile), searchFromDir)
		if lockErr != nil && n.spec.Vulnerability != nil {
			// Without the lock file, no dependency using a version constraint can be scanned
			log.Warningf("%s: skipping the dependencies of %q using a version constraint", lockErr, relativeFoundFile)
		}

		lockDir, lockFilePrefix := lockFileLocation(filepath.Dir(foundFile), locked)

		lockSupport, skip := managers.detectLockFileSupport(lockDir)
		if skip {
			continue
		}

		// Each lock file target reports the version its own lock file holds
		projectDir := filepath.Dir(foundFile)
		var npmLocked, yarnLocked, pnpmLocked lockedVersions
		if lockSupport.npm {
			npmLocked = loadSiblingLockedVersions("package-lock.json", lockDir, projectDir, locked)
		}
		if lockSupport.yarn {
			yarnLocked = loadSiblingLockedVersions("yarn.lock", lockDir, projectDir, locked)
		}
		if lockSupport.pnpm {
			pnpmLocked = loadSiblingLockedVersions("pnpm-lock.yaml", lockDir, projectDir, locked)
		}

		data, err := loadPackageJsonData(foundFile)

		if err != nil {
			log.Debugln(err)
			continue
		}

		// unresolvedDependencies collects the dependencies dropped for lack of an installed version, so the
		// user is told about them at once rather than getting a silently incomplete vulnerability report.
		var unresolvedDependencies []string

		getManifest := func(dependencies map[string]string, dependencyType string) {
			if len(dependencies) == 0 {
				log.Debugf("no NPM %s found in %q\n", dependencyType, foundFile)
				return
			}
			for dependencyName, dependencyVersion := range dependencies {
				if !isVersionConstraintSupported(dependencyName, dependencyVersion) {
					continue
				}

				if len(n.spec.Ignore) > 0 {
					if n.spec.Ignore.isMatchingRules(n.rootDir, relativeFoundFile, dependencyName, dependencyVersion) {
						log.Debugf("Ignoring NPM package %q from %q, as matching ignore rule(s)\n", dependencyName, relativeFoundFile)
						continue
					}
				}

				if len(n.spec.Only) > 0 {
					if !n.spec.Only.isMatchingRules(n.rootDir, relativeFoundFile, dependencyName, dependencyVersion) {
						log.Debugf("Ignoring NPM package %q from %q, as not matching only rule(s)\n", dependencyName, relativeFoundFile)
						continue
					}
				}

				isVersionConstraint := isVersionConstraintSpecified(
					dependencyName,
					dependencyVersion)

				params := manifestTemplateParams{
					ManifestName:    fmt.Sprintf("Bump %q package version", dependencyName),
					SourceID:        npmIdentifier,
					SourceName:      fmt.Sprintf("Get %q package version", dependencyName),
					SourceKind:      npmIdentifier,
					SourceNPMName:   dependencyName,
					SourceNpmrcPath: n.npmrcPath,
					TargetID:        npmIdentifier,
					TargetName:      fmt.Sprintf("Bump %q package version to {{ source \"npm\" }}", dependencyName),
					// NPM package allows dot in package name which has a different meaning in Dasel query
					// Therefor we must escape it for Dasel query to work
					TargetKey:                fmt.Sprintf("%s.%s", dependencyType, strings.ReplaceAll(dependencyName, ".", `\.`)),
					TargetPackageJsonEnabled: !lockSupport.yarn && !lockSupport.pnpm && !lockSupport.npm,
					TargetWorkdir:            filepath.Dir(relativeFoundFile),
					TargetLockFilePrefix:     lockFilePrefix,
					TargetNewVersion:         fmt.Sprintf("{{ source %q }}", npmIdentifier),
					File:                     relativeFoundFile,
					ScmID:                    n.scmID,
				}

				if n.spec.Vulnerability != nil {
					currentVersion := dependencyVersion
					if isVersionConstraint {
						currentVersion = locked.version(dependencyName, dependencyVersion)
					}

					if _, err := semver.StrictNewVersion(currentVersion); err != nil {
						log.Debugf("Ignoring NPM package %q from %q, as no installed version could be identified for %q\n", dependencyName, relativeFoundFile, dependencyVersion)
						unresolvedDependencies = append(unresolvedDependencies, dependencyName)
						continue
					}

					// The pipeline name contains the fixed version, so it can be used as pullrequest title
					params.ManifestName = params.TargetName
					params.SourceName = fmt.Sprintf("Get lowest %q package version without known vulnerabilities", dependencyName)
					params.SourceKind = "vulnerability/osv"
					params.Vulnerability = n.spec.Vulnerability
					params.CurrentVersion = currentVersion
				} else {
					sourceVersionFilterKind, sourceVersionFilterPattern, sourceVersionFilterRegex := n.routineVersionFilter(
						dependencyName, dependencyVersion, relativeFoundFile, isVersionConstraint, locked)

					params.SourceVersionFilterKind = sourceVersionFilterKind
					params.SourceVersionFilterPattern = sourceVersionFilterPattern
					params.SourceVersionFilterRegex = sourceVersionFilterRegex
					params.SourceURL = n.url
					params.SourceRegistryToken = n.registryToken
					params.SourceAllowDeprecatedVersion = n.spec.AllowDeprecatedVersion
					params.SourceAge = n.ageFilter.Spec
				}

				exact := isExactVersion(dependencyVersion)
				currentVersion := func(locked lockedVersions) string {
					// A security update replaces the version it scanned
					if n.spec.Vulnerability != nil {
						return params.CurrentVersion
					}
					return installedVersion(dependencyName, dependencyVersion, exact, locked)
				}
				if lockSupport.npm {
					params.TargetNPMCurrentVersion = currentVersion(npmLocked)
					params.TargetNPMCommand = getTargetCommand(npmIdentifier, dependencyName, exact)
				}
				if lockSupport.yarn {
					params.TargetYarnCurrentVersion = currentVersion(yarnLocked)
					cmd := "yarn"
					if _, supportsYarnLock := managers.checkNpm(); supportsYarnLock {
						cmd = npmIdentifier
					}
					params.TargetYarnCommand = getTargetCommand(cmd, dependencyName, exact)
				}
				if lockSupport.pnpm {
					params.TargetPnpmCurrentVersion = currentVersion(pnpmLocked)
					params.TargetPnpmCommand = getTargetCommand("pnpm", dependencyName, exact)
				}

				manifest := bytes.Buffer{}
				if err := tmpl.Execute(&manifest, params); err != nil {
					log.Debugln(err)
					continue
				}

				manifests = append(manifests, manifest.Bytes())
			}
		}

		getManifest(data.Dependencies, "dependencies")
		getManifest(data.DevDependencies, "devDependencies")

		// The lock file error already reported the dependencies it drops
		if lockErr == nil && n.spec.Vulnerability != nil {
			n.reportUnresolvedDependencies(unresolvedDependencies, relativeFoundFile, locked)
		}
	}

	log.Printf("%v manifests identified", len(manifests))

	return manifests, nil
}

// lowerBound returns pattern without any version lower than installedVersion, when an age
// filter is defined and doesn't allow a downgrade.
func (n Npm) lowerBound(pattern, installedVersion string) string {
	switch {
	case n.ageFilter.NeverDowngrade():
		return version.BoundPattern(pattern, installedVersion)
	case n.ageFilter.MayDowngrade() && (pattern == "" || pattern == "*"):
		return version.UnboundedPattern(installedVersion)
	default:
		return pattern
	}
}

// routineVersionFilter returns the version filter of the source looking for a newer version of a
// dependency, outside security updates. Unless the age filter allows a downgrade, the filter never
// accepts a version lower than the installed one when it's known, so a source whose newer versions
// are filtered out, such as by an age filter, finds nothing rather than a downgrade.
func (n Npm) routineVersionFilter(dependencyName, dependencyVersion, relativeFoundFile string, isVersionConstraint bool, locked lockedVersions) (sourceVersionFilterKind, sourceVersionFilterPattern, sourceVersionFilterRegex string) {
	var err error

	sourceVersionFilterKind = "semver"
	sourceVersionFilterPattern = dependencyVersion
	sourceVersionFilterRegex = "*"

	// lockedVersion is the version installed for a version constraint, when a lock file resolves it.
	// It bounds the search, so a source whose newer versions are filtered out, such as by
	// an age filter, never falls back to a version older than the installed one.
	lockedVersion := ""
	if isVersionConstraint {
		v := locked.version(dependencyName, dependencyVersion)
		if _, err := semver.StrictNewVersion(v); err == nil {
			lockedVersion = v
		}
	}

	if isVersionConstraint && !n.ignoreVersionConstraint {
		/*
			A lock file out of sync with package.json, such as "1.3.0" for "~1.2.0", would leave
			no version to match, so the constraint is then kept as is.
		*/
		bound := lockedVersion
		if !satisfiesConstraint(dependencyVersion, lockedVersion) {
			bound = ""
		}
		sourceVersionFilterPattern = n.lowerBound(dependencyVersion, bound)
	}

	if isVersionConstraint && n.ignoreVersionConstraint {
		sourceVersionFilterPattern = n.lowerBound("*", lockedVersion)

		if !n.spec.VersionFilter.IsZero() && dependencyVersion != "latest" {
			// Without an age filter, the version is guessed from the constraint, as it was before
			guessedVersion := ""
			if !n.ageFilter.Spec.IsZero() {
				guessedVersion = lockedVersion
			}
			if guessedVersion == "" {
				guessedVersion, err = convertSemverVersionConstraintToVersion(dependencyVersion)
				if err != nil {
					log.Debugf("converting version constraint to version: %s", err)
					guessedVersion = ""
				}
			}
			sourceVersionFilterKind = n.versionFilter.Kind
			sourceVersionFilterPattern, err = n.ageFilter.GreaterThanPattern(&n.versionFilter, guessedVersion)
			sourceVersionFilterRegex = n.versionFilter.Regex
			if err != nil {
				log.Debugf("building version filter pattern: %s", err)
				sourceVersionFilterPattern = n.lowerBound("*", lockedVersion)
			}
		}
	}

	if isVersionConstraint && !n.ignoreVersionConstraint && !n.spec.VersionFilter.IsZero() {
		// User want to respect the version constraint defined in package.json
		// but also want to apply a version filter on top of it.
		// This is not supported at this time as we don't have a clear use case.
		log.Warningf("NPM package %q from %q: Ignoring version filter as version constraint %q is defined and ignoreVersionConstraints is set to false", dependencyName, relativeFoundFile, dependencyVersion)
		log.Warningf("NPM package %q from %q: If you want to apply a version filter, please set ignoreVersionConstraints to true", dependencyName, relativeFoundFile)
	}

	/*
		Pattern order
			1. Reuse version constraint defined from package.json
			2. If no version constraint defined then convert the version to ">=x.y.z"
			3. If no version constraint defined but versionfilter defined in the manifest
			   then we use that version filter kind and pattern
	*/

	if !isVersionConstraint {
		sourceVersionFilterPattern = ">=" + dependencyVersion
		if n.ageFilter.MayDowngrade() {
			sourceVersionFilterPattern = version.UnboundedPattern(dependencyVersion)
		}

		if !n.spec.VersionFilter.IsZero() {
			sourceVersionFilterKind = n.versionFilter.Kind
			sourceVersionFilterPattern, err = n.ageFilter.GreaterThanPattern(&n.versionFilter, dependencyVersion)
			sourceVersionFilterRegex = n.versionFilter.Regex
			if err != nil {
				log.Debugf("building version filter pattern: %s", err)
				sourceVersionFilterPattern = n.lowerBound("*", dependencyVersion)
			}
		}
	}

	return sourceVersionFilterKind, sourceVersionFilterPattern, sourceVersionFilterRegex
}

// satisfiesConstraint returns true if v, or its release without any prerelease, satisfies the
// constraint. A prerelease is also compared as its release, since a constraint without
// prerelease, such as "^1.2.0", rejects every prerelease.
func satisfiesConstraint(constraint, v string) bool {
	c, err := semver.NewConstraint(constraint)
	if err != nil {
		return false
	}

	parsed, err := semver.NewVersion(v)
	if err != nil {
		return false
	}

	if c.Check(parsed) {
		return true
	}

	return c.Check(semver.New(parsed.Major(), parsed.Minor(), parsed.Patch(), "", ""))
}
