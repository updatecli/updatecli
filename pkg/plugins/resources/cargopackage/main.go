package cargopackage

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	sv "github.com/Masterminds/semver/v3"
	"github.com/updatecli/updatecli/pkg/plugins/utils/cargo"

	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

const (
	// URL of the default Crates index api
	cratesDefaultIndexApiUrl string = "https://crates.io/api/v1/crates"
)

// CargoPackage defines a resource of type "cargopackage"
type CargoPackage struct {
	spec Spec
	// versionFilter holds the "valid" version.filter, that might be different from the user-specified filter (Spec.VersionFilter)
	versionFilter version.Filter
	foundVersion  version.Version
	packageData   PackageData
	registry      cargo.Registry
	isSCM         bool
	webClient     httpclient.HTTPClient
}

type PackageVersion struct {
	Num     string `json:"num,omitempty"`
	Version string `json:"vers,omitempty"`
	Yanked  bool   `json:"yanked"`
	// CreatedAt is the publication date returned by the crates.io API, registry indexes have none.
	CreatedAt string `json:"created_at,omitempty"`
}

type PackageCrate struct {
	Name string `json:"name"`
}

type PackageData struct {
	Crate    PackageCrate     `json:"crate"`
	Versions []PackageVersion `json:"versions"`
}

// New returns a reference to a newly initialized CargoPackage object from a cargopackage.Spec
// or an error if the provided Spec triggers a validation error.
func New(spec interface{}, isSCM bool) (*CargoPackage, error) {

	newSpec := Spec{}

	err := mapstructure.Decode(spec, &newSpec)
	if err != nil {
		return nil, err
	}

	if newSpec.IndexUrl != "" {
		log.Infof("IndexURL IS SET, but not used")
		switch newSpec.Registry.URL != "" {
		case true:
			log.Warningf("Registry.URL and IndexUrl are mutually exclusive, unset indexurl")
			newSpec.IndexUrl = ""
		case false:
			log.Warningf("indexurl is deprecated in favor of registry.url")
			newSpec.Registry.URL = newSpec.IndexUrl
			newSpec.IndexUrl = ""
		}
	}

	if !newSpec.Registry.Validate() {
		return nil, fmt.Errorf("invalid registry configuration")
	}

	if err := newSpec.Age.Validate(); err != nil {
		return nil, fmt.Errorf("wrong age spec: %w", err)
	}

	newFilter, err := newSpec.VersionFilter.Init()
	if err != nil {
		return nil, err
	}

	webClient := httpclient.NewThrottledRetryClient(1*time.Second, 1)
	newResource := &CargoPackage{
		spec:          newSpec,
		versionFilter: newFilter,
		isSCM:         isSCM,
		registry:      newSpec.Registry,
		webClient:     webClient,
	}

	if !newResource.isSCM && newSpec.Registry.RootDir == "" && newSpec.Registry.URL == "" {
		newResource.registry.URL = cratesDefaultIndexApiUrl
	}

	return newResource, nil
}

// Changelog returns the changelog for this resource, or an empty string if not supported
func (cp *CargoPackage) Changelog(from, to string) *result.Changelogs {
	return nil
}

// GetVersions fetch all versions of the Cargo package
// With an age filter, the versions returned are the ones matching it.
func (cp *CargoPackage) getVersions(ctx context.Context) (v string, versions []string, err error) {
	cp.packageData, err = cp.getPackageData(ctx)

	if err != nil {
		return "", nil, err
	}

	var published []PackageVersion
	for _, value := range cp.packageData.Versions {
		if !value.Yanked {
			published = append(published, value)
			versions = append(versions, value.Num)
		}
	}

	if len(versions) == 0 {
		// No versions found
		return "", versions, nil
	}

	if !cp.spec.Age.IsZero() {
		return cp.versionMatchingAge(published, versions)
	}

	sortVersions(versions)
	cp.foundVersion, err = cp.versionFilter.Search(versions)
	if err != nil {
		return "", nil, err
	}

	return cp.foundVersion.GetVersion(), versions, nil
}

// versionMatchingAge returns the version selected by the version filter among the published
// versions matching the age filter, and those versions.
//
// Every version matching the version filter still cooling down is an age hold rather than a
// lookup failure, so it returns age.ErrNoVersionMatchingAge for callers to skip rather than fail.
// So does a registry reporting no release date, such as a registry index, as the age filter
// can't be applied.
func (cp *CargoPackage) versionMatchingAge(published []PackageVersion, versions []string) (string, []string, error) {
	kept, dated := filterVersionsByAge(published, cp.spec.Age)

	if len(dated) == 0 {
		return "", kept, fmt.Errorf("%w for the cargo package %q: the registry reports no release date", age.ErrNoVersionMatchingAge, cp.spec.Package)
	}

	sortVersions(kept)
	sortVersions(dated)

	found, err := age.Search(&cp.versionFilter, dated, kept)
	if err != nil {
		if errors.Is(err, age.ErrNoVersionMatchingAge) {
			return "", kept, fmt.Errorf("%w for the cargo package %q", err, cp.spec.Package)
		}

		// While no version passes the age filter, a version the filter matches may only lack a
		// release date, which the age filter can't check
		if len(kept) == 0 && age.MatchesUndated(&cp.versionFilter, versions, dated) {
			return "", kept, fmt.Errorf("%w for the cargo package %q: the registry reports no release date for the versions matching %q",
				age.ErrNoVersionMatchingAge, cp.spec.Package, cp.versionFilter.Pattern)
		}

		return "", nil, err
	}

	cp.foundVersion = found
	return found.GetVersion(), kept, nil
}

// sortVersions sorts versions from the lowest to the highest, as the latest version filter kind
// picks the last one. Sorting them as text would put 0.10.0 before 0.9.0. A version that isn't
// semantic, which a registry shouldn't publish, is sorted as text before the others.
func sortVersions(versions []string) {
	parsed := make(map[string]*sv.Version, len(versions))
	for _, v := range versions {
		if p, err := sv.NewVersion(v); err == nil {
			parsed[v] = p
		}
	}

	sort.SliceStable(versions, func(i, j int) bool {
		vi, vj := parsed[versions[i]], parsed[versions[j]]
		switch {
		case vi != nil && vj != nil:
			return vi.LessThan(vj)
		case vi == nil && vj == nil:
			return versions[i] < versions[j]
		default:
			return vi == nil
		}
	})
}

func getPackageFileDir(packageName string) (string, error) {
	if packageName == "" {
		err := errors.New("got empty package name")
		log.Errorf("%q\n", err)
		return "", err
	}
	switch packageNameLen := len(packageName); packageNameLen {
	case 1:
		return fmt.Sprintf("%d", packageNameLen), nil
	case 2:
		return fmt.Sprintf("%d", packageNameLen), nil
	case 3:
		return fmt.Sprintf("%d/%s", packageNameLen, string(packageName[0])), nil
	default:
		return fmt.Sprintf("%s/%s", packageName[0:2], packageName[2:4]), nil
	}
}

func (cp *CargoPackage) getPackageDataFromApi(ctx context.Context, name string, indexUrl string) (PackageData, error) {
	packageUrl := fmt.Sprintf("%s/%s", indexUrl, name)

	req, err := http.NewRequestWithContext(ctx, "GET", packageUrl, nil)
	if err != nil {
		log.Errorf("something went wrong while getting cargo api data %q\n", err)
		return PackageData{}, err
	}

	if cp.registry.Auth.Token != "" {
		format := "Bearer %s"
		if cp.registry.Auth.HeaderFormat != "" {
			format = cp.registry.Auth.HeaderFormat
		}
		req.Header.Set("Authorization", fmt.Sprintf(format, cp.registry.Auth.Token))
	}

	res, err := cp.webClient.Do(req)
	if err != nil {
		log.Errorf("something went wrong while getting cargo api data %q\n", err)
		return PackageData{}, err
	}
	defer res.Body.Close()

	var d PackageData
	err = json.NewDecoder(res.Body).Decode(&d)
	if err != nil && err != io.EOF {
		log.Errorf("something went wrong while reading cargo api data%q\n", err)
		return PackageData{}, err
	}
	return d, nil
}

func (cp *CargoPackage) getPackageDataFromFS(name string, indexDir string) (PackageData, error) {
	var pd PackageData
	pd.Crate.Name = name
	packageDir, err := getPackageFileDir(name)
	if err != nil {
		log.Errorf("something went wrong while getting the package directory from its name %q\n", err)
		return pd, err
	}
	packageFilePath := filepath.Join(indexDir, packageDir, name)
	packageInfoFile, err := os.Open(packageFilePath)
	if err != nil {
		return pd, nil
	}
	defer func(packageInfoFile *os.File) {
		err := packageInfoFile.Close()
		if err != nil {
			log.Errorf("something went wrong while cleaning the package file %q\n", err)
		}
	}(packageInfoFile)

	scanner := bufio.NewScanner(packageInfoFile)
	for scanner.Scan() {
		var packageVersion PackageVersion
		err = json.Unmarshal(scanner.Bytes(), &packageVersion)
		if err != nil {
			log.Errorf("something went wrong while parsing the version %q\n", err)
		}
		if packageVersion.Yanked {
			continue
		}
		// File index store version info in Version Field
		packageVersion.Num = packageVersion.Version
		pd.Versions = append(pd.Versions, packageVersion)
	}
	return pd, nil
}

// Get package data from Json API
func (cp *CargoPackage) getPackageData(ctx context.Context) (PackageData, error) {
	if cp.registry.RootDir != "" {
		return cp.getPackageDataFromFS(cp.spec.Package, cp.registry.RootDir)
	}
	return cp.getPackageDataFromApi(ctx, cp.spec.Package, cp.registry.URL)
}

// ReportConfig returns a new configuration with only the necessary configuration fields
// to identify the resource without any sensitive information or context specific data.
func (cp *CargoPackage) ReportConfig() interface{} {
	return Spec{
		IndexUrl: cp.spec.IndexUrl,
		Registry: cp.spec.Registry,
		Package:  cp.spec.Package,
		Version:  cp.spec.Version,
		Age:      cp.spec.Age,
	}
}
