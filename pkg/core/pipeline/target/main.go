package target

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	jschema "github.com/invopop/jsonschema"
	"github.com/updatecli/updatecli/pkg/core/jsonschema"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

var (
	// ErrWrongConfig is returned when a target spec has missing attributes which are mandatory
	ErrWrongConfig = errors.New("wrong target configuration")
)

// Target defines which file needs to be updated based on source output
type Target struct {
	// Result store the condition result after a target run.
	Result *result.Target
	// Config defines target input parameters
	Config Config
	// ToPush defines if a target was executed in ToPush mode
	ToPush bool
	// DryRun defines if a target was executed in DryRun mode
	DryRun bool
	// Scm stores scm information
	Scm *scm.ScmHandler
	// BaseDir is the directory the relative paths of this target resolve against
	// when no scm is attached. Empty means the process working directory.
	BaseDir string
	// Manifest tells where the "manifest://" paths of this resource resolve.
	Assets pathresolver.ManifestAssets
}

// Config defines target parameters
type Config struct {
	// ResourceConfig defines target input parameters
	resource.ResourceConfig `yaml:",inline"`
	// dependsonchange enables the mechanism to check if the dependant target(s) have made a change.
	// If the dependant target(s) have not made a change the target will be skipped.
	//
	// default:
	//   false
	DependsOnChange bool `yaml:",omitempty"`
	// ! Deprecated - please use all lowercase `sourceid`
	DeprecatedSourceID string `yaml:"sourceID,omitempty" jsonschema:"-"`
	// disablesourceinput disables the mechanism to retrieve a default value from a source.
	// For example, if true, source information like changelog will not be accessible for a github/pullrequest action.
	//
	// default:
	//  false
	DisableSourceInput bool `yaml:",omitempty"`
	// sourceid specifies where retrieving the default value.
	//
	// default:
	//   if only one source is defined, then sourceid is set to that sourceid.
	SourceID string `yaml:",omitempty"`
	// ! Deprecated - please use DependsOn with `condition#conditionid` keys
	//
	// conditionids specifies the list of conditions to be evaluated before running the target.
	// if at least one condition is not met, the target will be skipped.
	//
	// default:
	//   by default, all conditions are evaluated.
	DeprecatedConditionIDs []string `yaml:"conditionids,omitempty"`
	// disableconditions disables the mechanism to evaluate all conditions before running the target.
	//
	// default:
	//   false
	//
	// remark:
	//  It's possible to only monitor specific conditions by setting disableconditions to true
	//  and using DependsOn with `condition#conditionid` keys
	DisableConditions bool `yaml:"disableconditions,omitempty"`
}

// Check verifies if mandatory Targets parameters are provided and return false if not.
func (t *Target) Check() (bool, error) {
	ok := true
	required := []string{}

	if t.Config.Name == "" {
		required = append(required, "Name")
	}

	if len(required) > 0 {
		err := fmt.Errorf("%s Target parameter(s) required: [%v]", result.FAILURE, strings.Join(required, ","))
		return false, err
	}

	return ok, nil
}

// Run applies a specific target configuration
func (t *Target) Run(ctx context.Context, source string, o *Options) (err error) {
	var consoleOutput bytes.Buffer
	stopCapture := log.Capture(&consoleOutput)
	// The last defer runs first: stop capturing before saving the console output
	defer t.Result.SetConsoleOutput(&consoleOutput)
	defer stopCapture()

	failTargetRun := func() {
		t.Result.Result = result.FAILURE
		t.Result.Description = "something went wrong during pipeline execution"
	}

	if len(t.Config.Transformers) > 0 {
		source, err = t.Config.Transformers.Apply(source)
		if err != nil {
			failTargetRun()
			return err
		}
	}

	target, err := resource.New(t.Config.ResourceConfig)
	if err != nil {
		failTargetRun()
		return err
	}

	// A gitbranch target pushes the branch itself. There are no files to commit.
	isGitBranch := strings.EqualFold(t.Config.Kind, "gitbranch")
	dryRun := o.DryRun || (isGitBranch && !o.Push)

	// If no scm configuration provided then stop early
	if t.Scm == nil {
		err = target.Target(ctx, source, nil, pathresolver.New(nil, t.BaseDir, t.Assets).ForTarget(), dryRun, t.Result)
		if err != nil {
			failTargetRun()
			return err
		}

		// Could be improve to show attention description in yellow, success in green, failure in red
		log.Infof("%s - %s", t.Result.Result, t.Result.Description)

		return nil
	}

	_, err = t.Check()
	if err != nil {
		failTargetRun()
		return err
	}

	s := *t.Scm

	if err = s.Checkout(); err != nil {
		failTargetRun()
		return err
	}

	if isGitBranch && !dryRun && o.ExistingOnly {
		if skip, err := t.skipNewBranch(s); err != nil || skip {
			return err
		}
	}

	err = target.Target(ctx, source, s, pathresolver.New(s, t.BaseDir, t.Assets).ForTarget(), dryRun, t.Result)
	if err != nil {
		failTargetRun()
		return err
	}

	// Could be improve to show attention description in yellow, success in green, failure in red
	log.Infof("%s - %s", t.Result.Result, t.Result.Description)

	if !t.Result.Changed || isGitBranch {
		return nil
	}

	if !o.DryRun {
		if o.ExistingOnly {
			if skip, err := t.skipNewBranch(s); err != nil || skip {
				return err
			}
		}

		// targetCommit represents the local target commit option
		if o.Commit {
			if t.Result.Description == "" {
				failTargetRun()
				return fmt.Errorf("target has no change message")
			}

			if len(t.Result.Files) == 0 {
				failTargetRun()
				return fmt.Errorf("no changed file to commit")
			}

			if err := s.Add(t.Result.Files); err != nil {
				failTargetRun()
				return err
			}

			/*
				not every target have a name as it wasn't mandatory in the past
				so we use the description as a fallback
			*/
			commitMessage := t.Config.Name
			if commitMessage == "" {
				commitMessage = t.Result.Description
			}
			if err = s.Commit(ctx, commitMessage); err != nil {
				failTargetRun()
				return err
			}
		}

		if o.Push {
			t.ToPush = true
		}
	}

	return nil
}

func (t *Target) skipNewBranch(s scm.ScmHandler) (bool, error) {
	exists, err := s.IsRemoteWorkingBranchExist()
	if err != nil {
		return false, fmt.Errorf("checking if remote branch exists: %w", err)
	}
	if !exists {
		log.Infof("No new pipeline run will be created as the pipeline is running in existing-only mode")
		t.Result.Result = result.SKIPPED
		t.Result.Description = "pipeline is running in existing-only mode, skipping publish step"
	}
	return !exists, nil
}

func (t *Target) PushCommits() (err error) {

	if t.Scm == nil {
		return fmt.Errorf("scm is not configured for target %q", t.Config.Name)
	}

	s := *t.Scm

	t.Result.Scm.BranchReset, err = s.Push()
	if err != nil {
		t.Result.Result = result.FAILURE
		t.Result.Description = "failed to push commits"

		return fmt.Errorf("pushing commits for target %q: %s", t.Config.Name, err.Error())
	}

	return nil
}

// JSONSchema implements the json schema interface to generate the "target" jsonschema.
func (Config) JSONSchema() *jschema.Schema {
	type configAlias Config

	anyOfSpec := resource.GetResourceMapping()

	return jsonschema.AppendOneOfToJsonSchema(configAlias{}, anyOfSpec)
}

// Validate checks if a target configuration is valid
func (c *Config) Validate() error {
	// Handle scmID deprecation

	gotError := false

	missingParameters := []string{}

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

	// Handle sourceID deprecation
	if len(c.DeprecatedSourceID) > 0 {
		switch len(c.SourceID) {
		case 0:
			log.Warningf("%q is deprecated in favor of %q.", "sourceID", "sourceid")
			c.SourceID = c.DeprecatedSourceID
			c.DeprecatedSourceID = ""
		default:
			log.Warningf("%q and %q are mutually exclusive, ignoring %q",
				"sourceID", "sourceid", "sourceID")
		}
	}

	// Handle ConditionIDs deprecation
	if len(c.DeprecatedConditionIDs) > 0 {
		if len(c.DependsOn) > 0 {
			log.Warningf("%q and %q are mutually exclusive, ignoring %q", "conditionids", "dependson", "conditionids")
		} else {
			log.Warningf("%q is deprecated in favor of %q", "conditionids", "dependson")
			for _, condition := range c.DeprecatedConditionIDs {
				log.Warningf("%q is deprecated in favor of %q: %s", "conditionids", "dependson", condition)
				c.DependsOn = append(c.DependsOn, fmt.Sprintf("condition#%s", condition))
			}
			c.DeprecatedConditionIDs = []string{}
			c.DisableConditions = true
		}
	}

	err := c.Transformers.Validate()
	if err != nil {
		log.Errorln(err)
		gotError = true
	}

	if len(c.SourceID) > 0 && c.DisableSourceInput {
		log.Errorln("disablesourceinput is incompatible with sourceid, ignoring the latter")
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
