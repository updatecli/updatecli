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
}

// Config struct defines a source configuration
type Config struct {
	resource.ResourceConfig `yaml:",inline"`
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

	// The source is being executed: mark it as finalized so a reference to it
	// can be distinguished from a source still pending execution.
	s.Result.IsRun = true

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

	if sourceCache != nil {
		if entry, ok := sourceCache.Get(cacheKey); ok {
			log.Debugf("source cache hit for %q", s.Config.Name)
			s.Result.Information = entry.Information
			s.Result.Description = entry.Description
			s.Result.Result = entry.Result
			cacheHit = true
		}
	}

	if !cacheHit {
		source, err := resource.New(s.Config.ResourceConfig)
		if err != nil {
			s.Result.Result = result.FAILURE
			return err
		}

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

	if len(s.Config.Transformers) > 0 {
		s.Output, err = s.Config.Transformers.Apply(s.Output)
		if err != nil {
			s.Result.Result = result.FAILURE
			return err
		}
	}

	if !cacheHit && sourceCache != nil && s.Result.Result == result.SUCCESS {
		sourceCache.Set(cacheKey, cache.SourceEntry{
			Information: s.Result.Information,
			Description: s.Result.Description,
			Result:      s.Result.Result,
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

	if len(missingParameters) > 0 {
		log.Errorf("missing value for parameter(s) [%q]", strings.Join(missingParameters, ","))
		gotError = true
	}

	if gotError {
		return ErrWrongConfig
	}

	return nil
}
