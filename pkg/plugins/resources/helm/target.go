package helm

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/resources/yaml"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Target updates helm chart, it receives the default source value and a "dry-run" flag
// then return if it changed something or failed
func (c *Chart) Target(ctx context.Context, source string, scm scm.ScmHandler, pathResolver pathresolver.Resolver, dryRun bool, resultTarget *result.Target) error {
	var out bytes.Buffer
	err := c.ValidateTarget()
	if err != nil {
		return err
	}

	// A target writes to the chart, and a "manifest://" path names a file of the manifest,
	// never one of the repository being updated.
	if pathresolver.IsManifestPath(c.spec.Name) {
		return fmt.Errorf("chart %q is not allowed: a target cannot write to a %q path", c.spec.Name, pathresolver.ManifestPrefix)
	}

	yamlSpec := yaml.Spec{
		File: filepath.Join(c.spec.Name, c.spec.File),
		Key:  c.spec.Key,
	}

	if c.spec.Value != "" {
		yamlSpec.Value = c.spec.Value
	}

	yamlResource, err := yaml.New(yamlSpec)
	if err != nil {
		return err
	}

	err = yamlResource.Target(ctx, source, scm, pathResolver, dryRun, resultTarget)
	if err != nil {
		return fmt.Errorf("unable to update chart %s: %s", c.spec.Name, err)
	}

	chartPath := pathResolver.Join(c.spec.Name)

	err = c.MetadataUpdate(ctx, resultTarget.NewInformation, scm, pathResolver, dryRun, resultTarget)
	if err != nil {
		return fmt.Errorf("unable to update chart metadata: %s", err)
	}

	err = c.RequirementsUpdate(chartPath)
	if err != nil {
		return fmt.Errorf("unable to update chart requirements: %s", err)
	}

	if !dryRun && !c.spec.SkipPackaging {
		err = c.DependencyUpdate(&out, chartPath)

		log.Debug(out.String())

		if err != nil {
			return err
		}

	}

	resultTarget.Files = append(resultTarget.Files, chartPath)

	return err
}
