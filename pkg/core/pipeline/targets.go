package pipeline

import (
	"context"
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/source"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/vprefix"
	"github.com/updatecli/updatecli/pkg/plugins/resources/vulnerability/osv"
)

const (
	// osvKind is the resource kind of the OSV vulnerability plugin.
	osvKind = "vulnerability/osv"
)

var (
	// ErrRunTargets is return when at least one error happened during targets execution
	ErrRunTargets error = errors.New("something went wrong during pipeline execution")
	// scanVulnerabilities looks up the known vulnerabilities of a package update, tests replace it.
	scanVulnerabilities = osv.Scan
)

func (p *Pipeline) updateTarget(id, result string) {
	target := p.Targets[id]
	target.Result.Result = result
	p.Targets[id] = target
}

// RunTarget run a target by id
func (p *Pipeline) RunTarget(ctx context.Context, id string, sourceIds []string) (r string, changed bool, err error) {
	target := p.Targets[id]
	target.Config = p.Config.Spec.Targets[id]
	// Ensure the result named contains the up to date target name after templating
	target.Result.Name = target.Config.Name
	target.Result.DryRun = target.DryRun

	if skipLocalCheckoutShellTarget(id, &target) {
		p.Targets[id] = target
		return target.Result.Result, false, nil
	}

	err = target.Run(ctx, p.Sources[target.Config.SourceID].Output, &p.Options.Target)
	if err != nil {
		p.Report.Result = result.FAILURE
		target.Result.Result = result.FAILURE
		err = fmt.Errorf("%s", err)
	}

	sourceID := relatedSourceID(target.Config.SourceID, sourceIds)

	if !p.Options.DisableChangelog && sourceID != "" {
		// Once the source is executed, then it can retrieve its changelog
		// Any error means an empty changelog
		if source, found := p.Sources[sourceID]; found {
			c, err := resource.New(source.Config.ResourceConfig)

			if err == nil {

				changelogs := c.Changelog(target.Result.Information, source.OriginalOutput)

				if changelogs != nil {
					target.Result.Changelogs = *changelogs

					if log.IsDebug() {
						log.Subheading("Changelog")
						log.Debugf("%s", changelogs.String())
					}

				} else {
					log.Debugln("no changelog detected")
				}
			}
		}
	}

	if p.Options.VulnerabilityScan && sourceID != "" && target.Result.Result != result.FAILURE {
		if source, found := p.Sources[sourceID]; found {
			scanTargetVulnerabilities(ctx, &target, source)
		}
	}

	p.Targets[id] = target

	return target.Result.Result, target.Result.Changed, err
}

// relatedSourceID returns the source a target updates from: its sourceid, or else its single
// dependency. It returns "" when the target depends on several sources, as their order is not
// guaranteed.
func relatedSourceID(sourceID string, sourceIDs []string) string {
	if sourceID != "" {
		return sourceID
	}

	switch len(sourceIDs) {
	case 0:
		return ""
	case 1:
		return sourceIDs[0]
	default:
		log.Debugf("Target depends on too many sources to determine which one it updates from")
		return ""
	}
}

// scanTargetVulnerabilities looks up on osv.dev the known vulnerabilities of the package a target
// updates, from the version the target holds to the version of its source, and records them on the
// target result. The source must report a package URL. Any failure is only logged: a scan never fails
// a pipeline.
func scanTargetVulnerabilities(ctx context.Context, t *target.Target, s source.Source) {
	targetResult := t.Result

	if s.Result == nil || s.Result.Purl == "" || s.Result.Result != result.SUCCESS {
		return
	}

	// The source already describes the known vulnerabilities in its changelog.
	if s.Config.Kind == osvKind {
		return
	}

	// The target may not hold the source version, so the scan would describe another update.
	if !receivesSourceVersion(t, s) {
		log.Debugf("skipping vulnerability scan of %s: the target doesn't receive the source version as is", s.Result.Purl)
		return
	}

	if !osv.Scannable(s.Result.Purl) {
		log.Debugf("skipping vulnerability scan of %s: osv.dev doesn't know its type, or it may be a private package", s.Result.Purl)
		return
	}

	r, err := resource.New(s.Config.ResourceConfig)
	if err != nil {
		log.Debugf("skipping vulnerability scan of %s: %s", s.Result.Purl, err)
		return
	}

	if mayBePrivate(r, s) {
		log.Debugf("skipping vulnerability scan of %s: osv.dev can't be queried for it without disclosing a private package", s.Result.Purl)
		return
	}

	var name string
	if namer, ok := r.(resource.PackageNamer); ok {
		name = namer.PackageName()
	}

	// The raw source value follows the versioning of the package URL, unlike the transformed one.
	scanResult, err := scanVulnerabilities(ctx, s.Result.Purl, name, targetResult.Information, s.Result.Information)
	if err != nil {
		log.Debugf("ignoring vulnerability scan of %s: %s", s.Result.Purl, err)
		return
	}

	vulnerabilities := scanResult.Vulnerabilities
	targetResult.Vulnerabilities = &vulnerabilities

	if scanResult.Changelog != nil {
		targetResult.Changelogs = append(targetResult.Changelogs, *scanResult.Changelog)
		log.Debugf("%s", scanResult.Changelog.String())
	}

	if len(vulnerabilities.Fixed) > 0 || len(vulnerabilities.Remaining) > 0 {
		log.Infof("Known vulnerabilities (osv.dev): %d fixed, %d remaining", len(vulnerabilities.Fixed), len(vulnerabilities.Remaining))
	}
}

// mayBePrivate returns true when the plugin of a source tells its package may be private, or when a
// purl set in the manifest replaces the one of a plugin that knows its package identity, but inferred
// none or one osv.dev may not be queried for. Plugins infer none when the registry may be private,
// so the manifest purl must not lead to a private package name reaching osv.dev. A manifest purl is
// only trusted on its own for plugins with no package identity, such as file or yaml.
func mayBePrivate(r resource.Resource, s source.Source) bool {
	if checker, ok := r.(resource.PrivacyChecker); ok && checker.MayBePrivate() {
		return true
	}

	if s.InferredPurl != "" {
		return !osv.Scannable(s.InferredPurl)
	}

	_, identifier := r.(resource.Identifier)
	_, scmIdentifier := r.(resource.SCMIdentifier)

	return identifier || scmIdentifier
}

// receivesSourceVersion returns true when the target writes the version the source found, as is.
func receivesSourceVersion(t *target.Target, s source.Source) bool {
	switch {
	case t.Config.DisableSourceInput, len(t.Config.Transformers) > 0:
		return false
	// A source transformer changed the version.
	case !vprefix.Equal(s.Output, s.Result.Information):
		return false
	// The target must confirm it writes the source version: some, such as yaml with a value, write
	// their own value, and others report what they write in another form, such as the replace
	// pattern of a file target, which may hold any version. A scan describing a version the target
	// didn't write would claim fixes it doesn't make, so anything else is left unscanned.
	case !vprefix.Equal(t.Result.NewInformation, s.Output):
		return false
	}
	return true
}
