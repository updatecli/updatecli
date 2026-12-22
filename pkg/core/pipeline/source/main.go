package source

import (
	"bytes"
	"context"
	"errors"
	"strings"

	jschema "github.com/invopop/jsonschema"
	"github.com/updatecli/updatecli/pkg/core/log"

	"github.com/updatecli/updatecli/pkg/core/cache"
	"github.com/updatecli/updatecli/pkg/core/jsonschema"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/purl"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source defines how a value is retrieved from a specific source
type Source struct {
	// Result stores the source result after a source run.
	Result *result.Source
	// Output contains the value retrieved from a source
	Output string
	// OriginalOutput contains the raw value retrieved from a source before the transformation
	OriginalOutput string
	// Config defines a source specifications
	Config Config
	// Scm stores scm information
	Scm *scm.ScmHandler
	// BaseDir is the directory the relative paths of this source resolve against
	// when no scm is attached. Empty means the process working directory.
	BaseDir string
	// Manifest tells where the "manifest://" paths of this resource resolve.
	Assets pathresolver.ManifestAssets
	// InferredPurl is the package URL the plugin inferred during the last run, before the
	// manifest purl replaces it. Empty when the plugin can't tell which package it reads.
	InferredPurl string
}

// Config struct defines a source configuration
type Config struct {
	resource.ResourceConfig `yaml:",inline"`
	// purl defines the package URL identifying the package this source follows,
	// without version, such as "pkg:golang/stdlib" or "pkg:docker/library/nginx".
	//
	// default:
	//   The plugin infers it when it knows the queried package, such as with the
	//   dockerimage, npm or githubrelease kinds. It is empty otherwise.
	//
	// remarks:
	//   * Reports carry it, so tools such as Udash can group the sources following the
	//     same dependency, whatever their kind or parameters.
	//   * Set it on kinds reading a value from a file, such as yaml or json, or to give
	//     sources of different kinds the same identity.
	//   * Credentials and query parameters are removed from the registry url of an
	//     inferred purl, but a token carried in the url path, as with Cloudsmith or
	//     Gemfury registries, cannot be told from the rest of the path and is kept.
	//     Setting "purl" keeps the token out of the purl only: the source configuration,
	//     also carried by reports, still holds the registry url, so such a report is
	//     not safe to share unless its configuration leaves that url out too.
	//   * A purl that may carry a secret or a local path is refused. Its qualifiers
	//     must be ones of the purl specification, its url qualifiers remote http(s),
	//     ssh, git or oci urls without query or fragment, and its other qualifiers
	//     and subpath plain values. Credentials in a url are removed.
	Purl string `yaml:",omitempty"`
}

var (
	// ErrWrongConfig is returned when a condition spec has missing attributes which are mandatory
	ErrWrongConfig = errors.New("wrong source configuration")
)

// Run execute actions defined by the source configuration
func (s *Source) Run(ctx context.Context, sourceCache *cache.SourceCache) (err error) {

	var consoleOutput bytes.Buffer
	stopCapture := log.Capture(&consoleOutput)
	// The last defer runs first: stop capturing before saving the console output
	defer s.Result.SetConsoleOutput(&consoleOutput)
	defer stopCapture()

	var scmIdentity *cache.SCMIdentity
	if s.Scm != nil {
		sourceBranch, _, _ := (*s.Scm).GetBranches()
		scmIdentity = &cache.SCMIdentity{
			URL:    (*s.Scm).GetURL(),
			Branch: sourceBranch,
		}
	}

	cacheKey := cache.Key(s.Config.ResourceConfig, scmIdentity, s.BaseDir, s.Assets.Dir)
	cacheHit := false
	inferredPurl := ""

	// The manifest purl wins over the one the plugin infers.
	defer func() {
		s.InferredPurl = inferredPurl
		s.Result.Purl = inferredPurl
		if s.Config.Purl != "" {
			s.Result.Purl = s.Config.Purl
		}
	}()

	if sourceCache != nil {
		if entry, ok := sourceCache.Get(cacheKey); ok {
			log.Debugf("source cache hit for %q", s.Config.Name)
			s.Result.Information = entry.Information
			s.Result.Description = entry.Description
			s.Result.Result = entry.Result
			inferredPurl = entry.Purl
			cacheHit = true
		}
	}

	if !cacheHit {
		source, err := resource.New(s.Config.ResourceConfig)
		if err != nil {
			s.Result.Result = result.FAILURE
			return err
		}

		inferredPurl = inferPurl(source, scmURL(s.Scm))

		var scmHandler scm.ScmHandler
		if s.Scm != nil {
			scmHandler = *s.Scm

			err = scmHandler.Checkout()
			if err != nil {
				s.Result.Result = result.FAILURE
				return err
			}
		}

		err = source.Source(ctx, pathresolver.New(scmHandler, s.BaseDir, s.Assets), s.Result)
		if err != nil {
			s.Result.Result = result.FAILURE
			return err
		}
	}

	s.Output = s.Result.Information
	s.OriginalOutput = s.Result.Information

	log.Infof("%s %s", s.Result.Result, s.Result.Description)

	if s.Result.Result != result.SKIPPED && len(s.Config.Transformers) > 0 {
		s.Output, err = s.Config.Transformers.Apply(s.Output)
		if err != nil {
			s.Result.Result = result.FAILURE
			return err
		}
	}

	s.Result.TransformedInformation = s.Output

	if !cacheHit && sourceCache != nil && s.Result.Result == result.SUCCESS {
		sourceCache.Set(cacheKey, cache.SourceEntry{
			Information: s.Result.Information,
			Description: s.Result.Description,
			Result:      s.Result.Result,
			Purl:        inferredPurl,
		})
	}

	if len(s.Output) == 0 && s.Result.Result == result.SUCCESS {
		log.Debugln("empty source detected")
	}

	return err
}

// JSONSchema implements the json schema interface to generate the "source" jsonschema.
func (Config) JSONSchema() *jschema.Schema {

	type configAlias Config

	anyOfSpec := resource.GetResourceMapping()

	return jsonschema.AppendOneOfToJsonSchema(configAlias{}, anyOfSpec)
}

// Validate checks if a source configuration is valid
func (c *Config) Validate() error {
	gotError := false

	missingParameters := []string{}

	// Handle scmID deprecation
	if len(c.DeprecatedSCMID) > 0 {
		switch len(c.SCMID) {
		case 0:
			log.Warningf("%q is deprecated in favor of %q.", "scmID", "scmid")
			c.SCMID = c.DeprecatedSCMID
			c.DeprecatedSCMID = ""
		default:
			log.Warningf("%q and %q are mutually exclusive, ignoring %q",
				"scmID", "scmid", "scmID")
		}
	}

	// Validate that kind is set
	if len(c.Kind) == 0 {
		missingParameters = append(missingParameters, "kind")
	}

	// Handle depends_on deprecation
	if len(c.DeprecatedDependsOn) > 0 {
		switch len(c.DependsOn) == 0 {
		case true:
			log.Warningln("\"depends_on\" is deprecated in favor of \"dependson\".")
			c.DependsOn = c.DeprecatedDependsOn
			c.DeprecatedDependsOn = []string{}
		case false:
			log.Warningln("\"depends_on\" is ignored in favor of \"dependson\".")
			c.DeprecatedDependsOn = []string{}
		}
	}

	// Ensure kind is lowercase
	if c.Kind != strings.ToLower(c.Kind) {
		log.Warningf("kind value %q must be lowercase", c.Kind)
		c.Kind = strings.ToLower(c.Kind)
	}

	err := c.Transformers.Validate()
	if err != nil {
		log.Errorln(err)
		gotError = true
	}

	if c.Purl != "" {
		canonical, err := purl.Canonical(c.Purl)
		if err != nil {
			log.Errorf("invalid purl: %s", err)
			gotError = true
		} else {
			c.Purl = canonical
		}
	}

	if len(missingParameters) > 0 {
		log.Errorf("missing value for parameter(s) [%q]", strings.Join(missingParameters, ","))
		gotError = true
	}

	if gotError {
		return ErrWrongConfig
	}

	return nil
}

// inferPurl returns the package URL of the package the resource queries, when it
// knows it. Failing to infer it only logs a warning: the identity of a package is
// report metadata, which must never fail a pipeline.
//
// A resource reading the git repository of its scm, such as gittag, gets that scm url.
func inferPurl(r resource.Resource, scmURL string) string {
	var p string
	var err error

	if identifier, ok := r.(resource.Identifier); ok {
		p, err = identifier.Purl()
	}

	if p == "" && err == nil && scmURL != "" {
		if identifier, ok := r.(resource.SCMIdentifier); ok {
			p, err = identifier.PurlFromSCM(scmURL)
		}
	}

	if err != nil {
		log.Warningf("inferring the package url: %s", err)
		return ""
	}

	return p
}

// scmURL returns the url of the scm, or an empty string without scm.
func scmURL(handler *scm.ScmHandler) string {
	if handler == nil || *handler == nil {
		return ""
	}

	return (*handler).GetURL()
}
