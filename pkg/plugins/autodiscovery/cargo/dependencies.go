package cargo

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"text/template"

	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/cargo"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"

	"github.com/updatecli/updatecli/pkg/core/log"
)

var (
	// ValidFiles specifies accepted Cargo files.
	ValidFiles [1]string = [1]string{"Cargo.toml"}
)

type crateDependency struct {
	Name string
	// Package is the crate name of a dependency renamed in Cargo.toml, under which Cargo.lock lists it
	Package  string
	Registry string
	Version  string
	Inlined  bool
}

type crateMetadata struct {
	Name                       string
	CargoFile                  string
	CargoLockFile              string
	Workspace                  bool
	WorkspaceMembers           []crateMetadata
	WorkspaceDependencies      []crateDependency
	WorkspaceBuildDependencies []crateDependency
	WorkspaceDevDependencies   []crateDependency
	Dependencies               []crateDependency
	BuildDependencies          []crateDependency
	DevDependencies            []crateDependency
}

// crateName returns the name of the crate, which differs from the dependency name in Cargo.toml
// when the dependency is renamed. The registry, Cargo.lock and cargo commands know it by that name.
func (d crateDependency) crateName() string {
	if d.Package != "" {
		return d.Package
	}
	return d.Name
}

func (c Cargo) generateManifest(
	crate *crateMetadata,
	dependency *crateDependency,
	dependencyType string,
	dependencyTypeLabel string,
) (bytes.Buffer, error) {
	manifest := bytes.Buffer{}

	tmpl, err := template.New("manifest").Parse(age.ManifestTemplate + dependencyManifest)
	if err != nil {
		log.Errorln(err)
		return manifest, err
	}
	var existingSourceKey string
	if dependency.Inlined {
		existingSourceKey = fmt.Sprintf("get(%q).get(%q)", dependencyType, dependency.Name)
	} else {
		existingSourceKey = fmt.Sprintf("get(%q).get(%q).version", dependencyType, dependency.Name)
	}
	var ConditionQuery string
	if dependency.Inlined {
		ConditionQuery = fmt.Sprintf("get(%q).(?:-=%q)", dependencyType, dependency.Name)
	} else {
		ConditionQuery = fmt.Sprintf("get(%q).(?:-=%q).version", dependencyType, dependency.Name)
	}
	var TargetKey string
	if dependency.Inlined {
		TargetKey = fmt.Sprintf("get(%q).get(%q)", dependencyType, dependency.Name)
	} else {
		TargetKey = fmt.Sprintf("get(%q).get(%q).version", dependencyType, dependency.Name)
	}
	var Registry cargo.Registry
	if dependency.Registry != "" {
		if registry, found := c.spec.Registries[dependency.Registry]; found {
			Registry = registry
		}
	}

	filter := c.spec.VersionFilter
	if c.spec.VersionFilter.IsZero() {
		filter.Kind = version.SEMVERVERSIONKIND
		filter.Pattern = "*"
	}

	sourceVersionFilterKind := filter.Kind
	sourceVersionFilterPattern := filter.Pattern
	sourceVersionFilterRegex := filter.Regex

	if filter.Kind == version.SEMVERVERSIONKIND && filter.Pattern != "*" {
		sourceVersionFilterPattern = dependency.Version

		if isStrictSemver(dependency.Version) {

			sourceVersionFilterPattern, err = c.versionFilter.GreaterThanPattern(dependency.Version)
			if err != nil {
				log.Debugf("building version filter pattern: %s", err)
				sourceVersionFilterPattern = "*"
			}
		}
	}

	/*
		An age filter holding back the newest releases mustn't make the update fall back to a
		version lower than the one in use, which is the one Cargo.lock resolves when known.
	*/
	if filter.Kind == version.SEMVERVERSIONKIND && c.spec.Age.NeverDowngrade() {
		/*
			When Cargo.lock resolves several versions of the crate and can't tell which one the
			dependency uses, the version in use is unknown, so the dependency is skipped.
		*/
		locked, err := lockedVersion(c.lockedVersions(crate.CargoLockFile)[dependency.crateName()], dependency.Version)
		if err != nil {
			return manifest, fmt.Errorf("skipping %s %q of crate %q: %w", dependencyTypeLabel, dependency.Name, crate.Name, err)
		}

		currentVersion, err := requirementLowerBound(dependency.Version)
		/*
			Cargo.lock usually resolves a version above the requirement, but a stale one may
			resolve below a requirement raised in Cargo.toml, so the higher one bounds the update.
		*/
		if locked != "" && (err != nil || isHigherVersion(locked, currentVersion)) {
			currentVersion, err = locked, nil
		}
		/*
			Without a lower bound, the update could fall back below the version in use, so the
			dependency is skipped.
		*/
		if err != nil {
			return manifest, fmt.Errorf("skipping %s %q of crate %q: %w", dependencyTypeLabel, dependency.Name, crate.Name, err)
		}
		/*
			The pattern is built from the version in use rather than from the requirement, as
			Cargo.lock may resolve a higher one, which a patch or minor pattern built from the
			requirement wouldn't match. A prerelease in use also keeps accepting newer prereleases.
		*/
		sourceVersionFilterPattern, err = c.spec.Age.GreaterThanPattern(&c.versionFilter, currentVersion)
		if err != nil {
			return manifest, fmt.Errorf("skipping %s %q of crate %q: building version filter pattern: %w", dependencyTypeLabel, dependency.Name, crate.Name, err)
		}
	}

	cargoFile, err := filepath.Rel(c.rootDir, crate.CargoFile)
	if err != nil {
		return manifest, err
	}
	cargoLockFile := crate.CargoLockFile
	if cargoLockFile != "" {
		relCargoLockFile, err := filepath.Rel(c.rootDir, cargoLockFile)
		if err != nil {
			return manifest, err
		}
		cargoLockFile = relCargoLockFile
	}

	manifestName := fmt.Sprintf("deps(cargo): bump %s %q for %q crate", dependencyTypeLabel, dependency.Name, crate.Name)
	targetName := fmt.Sprintf("deps(cargo): bump crate %s %q to {{ source %q }}", dependencyTypeLabel, dependency.Name, dependency.Name)
	cargoLockTargetName := fmt.Sprintf("deps(cargo): update %s following bump crate %s %q to {{ source %q }}", cargoLockFile, dependencyTypeLabel, dependency.Name, dependency.Name)
	if crate.Workspace {
		manifestName = fmt.Sprintf("deps(cargo): bump %s %q", dependencyTypeLabel, dependency.Name)
		targetName = fmt.Sprintf("deps(cargo): bump %s %q to {{ source %q }}", dependencyTypeLabel, dependency.Name, dependency.Name)
		cargoLockTargetName = fmt.Sprintf("deps(cargo): update %s following bump %s %q to {{ source %q }}", cargoLockFile, dependencyTypeLabel, dependency.Name, dependency.Name)
	}

	params := struct {
		ActionID                   string
		ManifestName               string
		DependencyName             string
		CrateName                  string
		SourceID                   string
		SourceName                 string
		SourceVersionFilterKind    string
		SourceVersionFilterPattern string
		SourceVersionFilterRegex   string
		SourceAge                  age.Spec
		ExistingSourceID           string
		ExistingSourceName         string
		ExistingSourceKey          string
		ConditionID                string
		ConditionQuery             string
		CargoUpgradeAvailable      bool
		CargoFile                  string
		CargoLockFile              string
		CargoLockTargetName        string
		TargetID                   string
		TargetName                 string
		TargetKey                  string
		ScmID                      string
		WithRegistry               bool
		RegistrySCMID              string
		RegistryRootDir            string
		RegistryURL                string
		RegistryAuthToken          string
		RegistryHeaderFormat       string
	}{
		ActionID:                   c.actionID,
		ManifestName:               manifestName,
		DependencyName:             dependency.Name,
		CrateName:                  dependency.crateName(),
		SourceID:                   dependency.Name,
		SourceName:                 fmt.Sprintf("Get latest %q crate version", dependency.Name),
		SourceVersionFilterKind:    sourceVersionFilterKind,
		SourceVersionFilterPattern: sourceVersionFilterPattern,
		SourceVersionFilterRegex:   sourceVersionFilterRegex,
		SourceAge:                  c.spec.Age.Spec,
		ExistingSourceID:           fmt.Sprintf("%s-current-version", dependency.Name),
		ExistingSourceKey:          existingSourceKey,
		ExistingSourceName:         fmt.Sprintf("Get current %q crate version", dependency.Name),
		ConditionID:                dependency.Name,
		ConditionQuery:             ConditionQuery,
		CargoUpgradeAvailable:      c.cargoUpgradeAvailable,
		CargoFile:                  cargoFile,
		CargoLockFile:              cargoLockFile,
		TargetID:                   dependency.Name,
		TargetName:                 targetName,
		CargoLockTargetName:        cargoLockTargetName,
		TargetKey:                  TargetKey,
		ScmID:                      c.scmID,
		WithRegistry:               dependency.Registry != "",
		RegistrySCMID:              Registry.SCMID,
		RegistryRootDir:            Registry.RootDir,
		RegistryURL:                Registry.URL,
		RegistryAuthToken:          Registry.Auth.Token,
		RegistryHeaderFormat:       Registry.Auth.HeaderFormat,
	}

	if err := tmpl.Execute(&manifest, params); err != nil {
		log.Errorln(err)
		return manifest, err
	}
	return manifest, nil
}

func (c Cargo) discoverCargoDependenciesManifests() ([][]byte, error) {

	var manifests [][]byte

	searchFromDir := c.rootDir
	// If the spec.RootDir is an absolute path, then it as already been set
	// correctly in the New function.
	if c.spec.RootDir != "" && !path.IsAbs(c.spec.RootDir) {
		searchFromDir = filepath.Join(c.rootDir, c.spec.RootDir)
	}

	foundCargoFiles, err := findCargoFiles(
		searchFromDir,
		ValidFiles[:],
	)

	if err != nil {
		return nil, err
	}

	for _, foundCargoFile := range foundCargoFiles {
		log.Debugf("parsing file %q", foundCargoFile)

		// Retrieve Cargo dependencies for each crate
		crate, err := getCrateMetadata(filepath.Dir(foundCargoFile))
		if err != nil {
			log.Debugln(err)
			continue
		}
		/*
			cargo upgrade selects dependencies by crate name across the whole workspace, so the
			crates used under several names are counted over the root and every member.
		*/
		shared := sharedCrateNames(append([]crateMetadata{crate}, crate.WorkspaceMembers...)...)
		c.processCrateMetadata(&manifests, crate, shared)
		for _, member := range crate.WorkspaceMembers {
			c.processCrateMetadata(&manifests, member, shared)
		}
	}

	return manifests, nil
}

func (c Cargo) processCrateMetadata(
	manifests *[][]byte,
	crate crateMetadata,
	shared map[string]bool,
) {

	if crate.Name == "" && len(crate.WorkspaceMembers) == 0 {
		return
	}

	if len(crate.Dependencies) == 0 && len(crate.DevDependencies) == 0 && len(crate.WorkspaceDependencies) == 0 && len(crate.WorkspaceDevDependencies) == 0 {
		return
	}
	if crate.CargoLockFile != "" && !c.cargoAvailable && !c.cargoUpgradeAvailable {
		log.Warning("skipping, Cargo lock file detected but Updatecli couldn't detect nor the `cargo` command neither the `cargo upgrade` to update it in case of a Cargo.lock update")
		return
	}

	cr := crate

	dependencies := cr.Dependencies
	sort.Slice(dependencies, func(i, j int) bool {
		return dependencies[i].Name < dependencies[j].Name
	})
	buildDependencies := cr.BuildDependencies
	sort.Slice(buildDependencies, func(i, j int) bool {
		return buildDependencies[i].Name < buildDependencies[j].Name
	})
	devDependencies := cr.DevDependencies
	sort.Slice(devDependencies, func(i, j int) bool {
		return devDependencies[i].Name < devDependencies[j].Name
	})
	workspaceDependencies := cr.WorkspaceDependencies
	sort.Slice(workspaceDependencies, func(i, j int) bool {
		return workspaceDependencies[i].Name < workspaceDependencies[j].Name
	})
	workspaceBuildDependencies := cr.WorkspaceBuildDependencies
	sort.Slice(workspaceBuildDependencies, func(i, j int) bool {
		return workspaceBuildDependencies[i].Name < workspaceBuildDependencies[j].Name
	})
	workspaceDevDependencies := cr.WorkspaceDevDependencies
	sort.Slice(workspaceDevDependencies, func(i, j int) bool {
		return workspaceDevDependencies[i].Name < workspaceDevDependencies[j].Name
	})

	c.processDependencies(manifests, &crate, dependencies, "dependencies", "dependency", shared)
	c.processDependencies(manifests, &crate, buildDependencies, "build-dependencies", "build dependency", shared)
	c.processDependencies(manifests, &crate, devDependencies, "dev-dependencies", "dev dependency", shared)
	c.processDependencies(manifests, &crate, workspaceDependencies, "workspace.dependencies", "workspace dependency", shared)
	c.processDependencies(manifests, &crate, workspaceBuildDependencies, "workspace.build-dependencies", "workspace build dependency", shared)
	c.processDependencies(manifests, &crate, workspaceDevDependencies, "workspace.dev-dependencies", "workspace dev dependency", shared)
}

func (c Cargo) processDependencies(
	manifests *[][]byte,
	crate *crateMetadata,
	dependencies []crateDependency,
	depType string,
	depTypeLabel string,
	shared map[string]bool,
) {

	for _, dependency := range dependencies {
		/*
			cargo upgrade selects a dependency by crate name across the workspace, so it would update
			every entry of a crate used under several names, such as downgrading "rand" to the version
			of a renamed "rand07", even in another member. The renamed entries are skipped, while the update of the others only gives
			them a compatible bump.
		*/
		if c.cargoUpgradeAvailable && dependency.Package != "" && shared[dependency.crateName()] {
			log.Debugf("skipping %s %q of %q, as its crate %q is used under several names, which cargo upgrade can't tell apart",
				depTypeLabel, dependency.Name, crate.CargoFile, dependency.crateName())
			continue
		}

		relativeFoundCargoFile, err := filepath.Rel(c.rootDir, crate.CargoFile)

		if err != nil {
			// Jump to the next Cargo if current failed
			log.Debugln(err)
			continue
		}

		if len(c.spec.Ignore) > 0 && c.spec.Ignore.isMatchingRules(c.rootDir, relativeFoundCargoFile, dependency.Registry, dependency.Name, dependency.Version) {
			log.Debugf("Ignoring %s.%s from %q, as matching ignore rule(s)\n", dependency.Registry, dependency.Name, crate.CargoFile)
			continue
		}
		if len(c.spec.Only) > 0 && !c.spec.Only.isMatchingRules(c.rootDir, relativeFoundCargoFile, dependency.Registry, dependency.Name, dependency.Version) {
			log.Debugf("Ignoring package %s.%s from %q, as not matching only rule(s)\n", dependency.Registry, dependency.Name, crate.CargoFile)
			continue
		}

		manifest, err := c.generateManifest(crate, &dependency, depType, depTypeLabel)
		if err != nil {
			log.Debugln(err)
			continue
		}
		*manifests = append(*manifests, manifest.Bytes())
	}
}

// sharedCrateNames returns the crates that several dependencies of the given Cargo.toml files
// use, such as "rand" for rand = "0.8" and rand07 = { package = "rand", version = "0.7" }.
func sharedCrateNames(crates ...crateMetadata) map[string]bool {
	count := map[string]int{}
	for _, crate := range crates {
		for _, dependencies := range [][]crateDependency{
			crate.Dependencies,
			crate.BuildDependencies,
			crate.DevDependencies,
			crate.WorkspaceDependencies,
			crate.WorkspaceBuildDependencies,
			crate.WorkspaceDevDependencies,
		} {
			for _, dependency := range dependencies {
				count[dependency.crateName()]++
			}
		}
	}

	shared := map[string]bool{}
	for name, n := range count {
		if n > 1 {
			shared[name] = true
		}
	}
	return shared
}
