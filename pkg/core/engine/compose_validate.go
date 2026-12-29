package engine

import (
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/compose"
	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
)

// ComposeValidateOptions tells ValidateCompose what to check.
type ComposeValidateOptions struct {
	// File is the compose file to check.
	File string
	// Strict reports warnings as errors.
	Strict bool
	// ComposeOnly checks the compose files without loading the manifests of their
	// policies, which needs no registry access.
	ComposeOnly bool
	// DisableTLS disables TLS verification when pulling a policy.
	DisableTLS bool
	// OnlyPolicyIDs and IgnoredPolicyIDs select the policies whose manifests are checked.
	OnlyPolicyIDs    []string
	IgnoredPolicyIDs []string
}

// ValidateCompose checks a compose file and the compose files it includes, then the
// manifests of their policies, as ValidateManifests does.
//
// It returns an error when a problem must fail the command.
func (e *Engine) ValidateCompose(options ComposeValidateOptions) error {

	log.Title("Compose Validation")

	composeProblems, fileCount, err := compose.Validate(options.File)
	if err != nil {
		return err
	}

	problems := make([]config.SchemaProblem, len(composeProblems))
	for i, problem := range composeProblems {
		severity := config.SeverityError
		if problem.Warning {
			severity = config.SeverityWarning
		}

		problems[i] = config.SchemaProblem{
			File:     problem.File,
			Path:     problem.Path,
			Severity: severity,
			Message:  problem.Message,
		}
	}

	errorCount := reportProblems(problems, options.Strict)

	// The policies of a broken compose file cannot be loaded reliably.
	switch {
	case errorCount > 0:
		return fmt.Errorf("%d compose problem(s) detected in %d compose file(s)", errorCount, fileCount)
	case len(problems) > 0:
		log.Infof("\n%s %d warning(s) detected in %d compose file(s)",
			result.ATTENTION, len(problems), fileCount)
	default:
		log.Infof("\n%s %d compose file(s) successfully validated", result.SUCCESS, fileCount)
	}

	if options.ComposeOnly {
		return nil
	}

	composeFiles, err := compose.New(options.File, map[string]bool{})
	if err != nil {
		return err
	}

	// A policy that cannot be loaded, such as one that cannot be pulled, does not stop the
	// manifests of the other policies from being validated.
	errs := []error{}

	for i := range composeFiles {
		manifests, err := composeFiles[i].GetPolicies(
			options.DisableTLS, options.OnlyPolicyIDs, options.IgnoredPolicyIDs)
		if err != nil {
			log.Errorf("%s", err)
			errs = append(errs, err)
		}

		e.Options.Manifests = append(e.Options.Manifests, manifests...)
	}

	if len(e.Options.Manifests) == 0 {
		log.Infof("No policy selected, no manifest to validate")
	} else {
		errs = append(errs, e.ValidateManifests(options.Strict))
	}

	return errors.Join(errs...)
}
