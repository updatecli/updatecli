package resource

import (
	"context"
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/core/transformer"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/eksaddon"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/eksami"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/eksversion"
	"github.com/updatecli/updatecli/pkg/plugins/resources/awsami"
	"github.com/updatecli/updatecli/pkg/plugins/resources/bazelmod"
	"github.com/updatecli/updatecli/pkg/plugins/resources/bazelregistry"
	"github.com/updatecli/updatecli/pkg/plugins/resources/cargopackage"
	"github.com/updatecli/updatecli/pkg/plugins/resources/csv"
	"github.com/updatecli/updatecli/pkg/plugins/resources/dockerdigest"
	"github.com/updatecli/updatecli/pkg/plugins/resources/dockerfile"
	"github.com/updatecli/updatecli/pkg/plugins/resources/dockerimage"
	"github.com/updatecli/updatecli/pkg/plugins/resources/file"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitbranch"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitcommit"
	giteaBranch "github.com/updatecli/updatecli/pkg/plugins/resources/gitea/branch"
	giteaRelease "github.com/updatecli/updatecli/pkg/plugins/resources/gitea/release"
	giteaTag "github.com/updatecli/updatecli/pkg/plugins/resources/gitea/tag"
	"github.com/updatecli/updatecli/pkg/plugins/resources/githubrelease"
	gitlabBranch "github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/branch"
	gitlabRelease "github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/release"
	gitlabTag "github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/tag"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gittag"
	"github.com/updatecli/updatecli/pkg/plugins/resources/go/gomod"
	golang "github.com/updatecli/updatecli/pkg/plugins/resources/go/language"
	gomodule "github.com/updatecli/updatecli/pkg/plugins/resources/go/module"
	"github.com/updatecli/updatecli/pkg/plugins/resources/hcl"
	"github.com/updatecli/updatecli/pkg/plugins/resources/helm"
	"github.com/updatecli/updatecli/pkg/plugins/resources/jenkins"
	"github.com/updatecli/updatecli/pkg/plugins/resources/json"
	"github.com/updatecli/updatecli/pkg/plugins/resources/maven"
	"github.com/updatecli/updatecli/pkg/plugins/resources/npm"
	"github.com/updatecli/updatecli/pkg/plugins/resources/pypi"
	"github.com/updatecli/updatecli/pkg/plugins/resources/shell"
	stashBranch "github.com/updatecli/updatecli/pkg/plugins/resources/stash/branch"
	stashTag "github.com/updatecli/updatecli/pkg/plugins/resources/stash/tag"
	"github.com/updatecli/updatecli/pkg/plugins/resources/systemd"
	"github.com/updatecli/updatecli/pkg/plugins/resources/temurin"
	terraformLock "github.com/updatecli/updatecli/pkg/plugins/resources/terraform/lock"
	terraformProvider "github.com/updatecli/updatecli/pkg/plugins/resources/terraform/provider"
	terraformRegistry "github.com/updatecli/updatecli/pkg/plugins/resources/terraform/registry"
	"github.com/updatecli/updatecli/pkg/plugins/resources/toml"
	"github.com/updatecli/updatecli/pkg/plugins/resources/toolversions"
	updateclihttp "github.com/updatecli/updatecli/pkg/plugins/resources/updateclihttp"
	vulnerabilityOsv "github.com/updatecli/updatecli/pkg/plugins/resources/vulnerability/osv"
	"github.com/updatecli/updatecli/pkg/plugins/resources/xml"
	"github.com/updatecli/updatecli/pkg/plugins/resources/yaml"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

type ResourceConfig struct {
	//"dependson" allows to specify the order of execution of resources.
	//It accepts a list of rules like "(resourceType#)resourceId(:booleanOperator)".
	//
	//The resourceType is optional and can be one of "condition", "source" or "target"
	//By default the resourceType is the current resource type
	//
	//The resourceId is the name of the resource to depend on
	//
	//The booleanOperator is optional and can be "AND" or "OR"
	//
	//examples:
	//    dependson:
	//      * condition#myCondition:and
	//      * source#mySource
	//
	//remarks:
	//  * The parameters "sourceid" and "conditionsids" affect the order of resource execution.
	//  * To avoid circular dependencies, the depended resource may need to remove any conditionids or set "disablesourceinput to true".
	DependsOn []string `yaml:",omitempty"`
	// name specifies the resource name
	Name string `yaml:",omitempty"`
	// kind specifies the resource kind which defines accepted spec value
	Kind string `yaml:",omitempty" jsonschema:"required"`
	// transformers defines how the default input value need to be transformed
	Transformers transformer.Transformers `yaml:",omitempty"`
	// spec specifies parameters for a specific resource kind
	Spec interface{} `yaml:",omitempty"`
	// scmid specifies the scm configuration key associated to the current resource
	SCMID string `yaml:",omitempty"` // SCMID references a uniq scm configuration
	//!deprecated, please use scmid
	//DeprecatedSCMID is kept for backward compatibility
	DeprecatedSCMID string `yaml:"scmID,omitempty" jsonschema:"-"`
	//!deprecated, please use dependson
	//DeprecatedDependsOn is kept for backward compatibility
	DeprecatedDependsOn []string `yaml:"depends_on,omitempty" jsonschema:"-"`
}

// New returns a newly initialized Resource or an error
func New(rs ResourceConfig) (resource Resource, err error) {
	kind := strings.ToLower(rs.Kind)

	if _, ok := GetResourceMapping()[kind]; !ok {
		return nil, fmt.Errorf("⚠ Don't support resource kind: %v", rs.Kind)
	}

	switch kind {
	case "aws/ami":

		return awsami.New(rs.Spec)

	case "aws/eksaddon":

		return eksaddon.New(rs.Spec)

	case "aws/eksami":

		return eksami.New(rs.Spec)

	case "aws/eksversion":

		return eksversion.New(rs.Spec)

	case "bazelmod":

		return bazelmod.New(rs.Spec)

	case "bazelregistry":

		return bazelregistry.New(rs.Spec)

	case "cargopackage":

		return cargopackage.New(rs.Spec, rs.SCMID != "")

	case "csv":

		return csv.New(rs.Spec)

	case "dockerdigest":

		return dockerdigest.New(rs.Spec)

	case "dockerfile":

		return dockerfile.New(rs.Spec)

	case "dockerimage":

		return dockerimage.New(rs.Spec)

	case "gitbranch":

		return gitbranch.New(rs.Spec)

	case "gitcommit":

		return gitcommit.New(rs.Spec)

	case "gitea/branch":

		return giteaBranch.New(rs.Spec)

	case "gitea/tag":

		return giteaTag.New(rs.Spec)

	case "gitea/release":

		return giteaRelease.New(rs.Spec)

	case "githubrelease":

		return githubrelease.New(rs.Spec)

	case "gitlab/branch":

		return gitlabBranch.New(rs.Spec)

	case "gitlab/tag":

		return gitlabTag.New(rs.Spec)

	case "gitlab/release":

		return gitlabRelease.New(rs.Spec)

	case "gittag":

		return gittag.New(rs.Spec)

	case "golang":

		return golang.New(rs.Spec)

	case "golang/gomod":

		return gomod.New(rs.Spec)

	case "golang/module":

		return gomodule.New(rs.Spec)

	case "file":

		return file.New(rs.Spec)

	case "hcl":

		return hcl.New(rs.Spec)

	case "helmchart":

		return helm.New(rs.Spec)

	case "http":

		return updateclihttp.New(rs.Spec)

	case "jenkins":

		return jenkins.New(rs.Spec)

	case "json":

		return json.New(rs.Spec)

	case "maven":

		return maven.New(rs.Spec)

	case "npm":

		return npm.New(rs.Spec)

	case "pypi":

		return pypi.New(rs.Spec)

	case "shell":

		return shell.New(rs.Spec)

	case "stash/branch":

		return stashBranch.New(rs.Spec)

	case "stash/tag":

		return stashTag.New(rs.Spec)

	case "systemd":

		return systemd.New(rs.Spec)

	case "terraform/file":

		return hcl.New(rs.Spec)

	case "temurin":

		return temurin.New(rs.Spec)

	case "terraform/lock":

		return terraformLock.New(rs.Spec)

	case "terraform/provider":

		return terraformProvider.New(rs.Spec)

	case "terraform/registry":

		return terraformRegistry.New(rs.Spec)

	case "toml":

		return toml.New(rs.Spec)

	case "toolversions":

		return toolversions.New(rs.Spec)

	case "vulnerability/osv":

		return vulnerabilityOsv.New(rs.Spec)

	case "xml":

		return xml.New(rs.Spec)

	case "yaml":

		return yaml.New(rs.Spec)

	default:

		return nil, fmt.Errorf("%s Don't support resource kind: %v", result.FAILURE, rs.Kind)
	}
}

// Identifier is implemented by the resources that know which package they query.
// It is optional: a resource not implementing it reports no package identity.
type Identifier interface {
	// Purl returns the canonical package URL of the queried package, without version,
	// such as "pkg:npm/%40updatecli/website". Build it with the pkg/core/purl helpers.
	Purl() (string, error)
}

// SCMIdentifier is implemented by the resources whose package is the git repository
// they read, such as gittag. When their spec names no repository, they read the one
// of the scm attached to the resource, which only the pipeline knows.
type SCMIdentifier interface {
	// PurlFromSCM returns the package URL of the package read through the scm cloned
	// from scmURL, or an empty string when the resource does not read the scm.
	PurlFromSCM(scmURL string) (string, error)
}

// PrivacyChecker is implemented by the resources whose package may be private although its
// package URL names no registry, such as a Go module read through a custom proxy. It is optional.
type PrivacyChecker interface {
	// MayBePrivate returns true when the package name must not be sent to a third party,
	// such as osv.dev.
	MayBePrivate() bool
}

// PackageNamer is implemented by the resources whose package name is case sensitive although
// its canonical package URL lower-cases it, such as a Go module path. It is optional.
type PackageNamer interface {
	// PackageName returns the name of the package as its ecosystem spells it,
	// such as "github.com/BurntSushi/toml".
	PackageName() string
}

// Resource allow to manipulate a resource that can be a source, a condition or a target
type Resource interface {
	// Source returns the resource value
	Source(ctx context.Context, pathResolver pathresolver.Resolver, sourceResult *result.Source) error
	// Condition checks if the resource is in the expected state
	Condition(ctx context.Context, version string, scm scm.ScmHandler, pathResolver pathresolver.Resolver) (pass bool, message string, err error)
	// Target updates the resource with the given value
	Target(ctx context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver, dryRun bool, targetResult *result.Target) (err error)
	// Changelog returns the changelog for this resource, or an empty string if not supported
	Changelog(from, to string) *result.Changelogs
	// ReportConfig returns a new resource configuration
	// with only the necessary configuration fields without any sensitive information
	// or context specific data.
	ReportConfig() interface{}
}

// Need to do reflect of ResourceConfig
func GetResourceMapping() map[string]interface{} {
	return map[string]interface{}{
		"aws/ami":            &awsami.Spec{},
		"aws/eksaddon":       &eksaddon.Spec{},
		"aws/eksami":         &eksami.Spec{},
		"aws/eksversion":     &eksversion.Spec{},
		"bazelmod":           &bazelmod.Spec{},
		"bazelregistry":      &bazelregistry.Spec{},
		"cargopackage":       &cargopackage.Spec{},
		"csv":                &csv.Spec{},
		"dockerdigest":       &dockerdigest.Spec{},
		"dockerfile":         &dockerfile.Spec{},
		"dockerimage":        &dockerimage.Spec{},
		"file":               &file.Spec{},
		"gittag":             &gittag.Spec{},
		"gitbranch":          &gitbranch.Spec{},
		"gitcommit":          &gitcommit.Spec{},
		"gitea/branch":       &giteaBranch.Spec{},
		"gitea/release":      &giteaRelease.Spec{},
		"gitea/tag":          &giteaTag.Spec{},
		"gitlab/branch":      &gitlabBranch.Spec{},
		"gitlab/release":     &gitlabRelease.Spec{},
		"gitlab/tag":         &gitlabTag.Spec{},
		"githubrelease":      &githubrelease.Spec{},
		"golang":             &golang.Spec{},
		"golang/gomod":       &gomod.Spec{},
		"golang/module":      &gomodule.Spec{},
		"hcl":                &hcl.Spec{},
		"helmchart":          &helm.Spec{},
		"http":               &updateclihttp.Spec{},
		"jenkins":            &jenkins.Spec{},
		"json":               &json.Spec{},
		"maven":              &maven.Spec{},
		"npm":                &npm.Spec{},
		"pypi":               &pypi.Spec{},
		"shell":              &shell.Spec{},
		"stash/branch":       &stashBranch.Spec{},
		"stash/tag":          &stashTag.Spec{},
		"systemd":            &systemd.Spec{},
		"temurin":            &temurin.Spec{},
		"terraform/file":     &hcl.Spec{},
		"terraform/lock":     &terraformLock.Spec{},
		"terraform/provider": &terraformProvider.Spec{},
		"terraform/registry": &terraformRegistry.Spec{},
		"toml":               &toml.Spec{},
		"toolversions":       &toolversions.Spec{},
		"vulnerability/osv":  &vulnerabilityOsv.Spec{},
		"xml":                &xml.Spec{},
		"yaml":               &yaml.Spec{},
	}
}

// GetReportConfig returns a clean version of the resource configuration
// without any sensitive information or context specific data.
func GetReportConfig(rs ResourceConfig) (any, error) {
	r, err := New(rs)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource %s: %w", rs.Kind, err)
	}

	newResourceConfig := rs
	newResourceConfig.Spec = r.ReportConfig()

	return newResourceConfig, nil
}
