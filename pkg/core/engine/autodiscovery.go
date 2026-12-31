package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline"
	"github.com/updatecli/updatecli/pkg/core/pipeline/action"
	"github.com/updatecli/updatecli/pkg/core/pipeline/autodiscovery"
	"github.com/updatecli/updatecli/pkg/core/pipeline/condition"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/source"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/core/version"
	"go.yaml.in/yaml/v4"
	"golang.org/x/exp/maps"
)

// LoadAutoDiscovery runs autodiscovery under the provided context so that
// crawler spans can be linked to the calling prepare span.
//
//nolint:funlen
func (e *Engine) LoadAutoDiscovery(ctx context.Context, defaultEnabled bool) error {
	// Default Autodiscovery pipeline
	if defaultEnabled {
		log.Debugf("Default Autodiscovery crawlers enabled")
		var defaultPipeline pipeline.Pipeline
		defaultConfig := &config.Config{
			Spec: config.Spec{
				Name:          "Local AutoDiscovery",
				AutoDiscovery: autodiscovery.GetDefaultCrawlerSpecs(),
			},
		}
		defaultConfig.SetManifestID("autodiscovery/default")

		err := defaultPipeline.Init(defaultConfig, pipeline.Options{})
		if err != nil {
			log.Errorln(err)
		} else {
			e.Pipelines = append(e.Pipelines, &defaultPipeline)
			e.configurations = append(e.configurations, defaultConfig)
		}
	}

	log.Title("Auto Discovery")

	enabled := false
	for id, p := range e.Pipelines {
		if p.Config.Spec.AutoDiscovery.Crawlers == nil {
			continue
		}
		enabled = true

		log.Title(p.Name)

		var actionConfig *action.Config
		var autodiscoveryScm scm.Scm
		var autodiscoveryAction action.Action
		var found bool

		// Crawlers walk the same tree the manifest resolves its own relative paths from.
		workDir := p.Config.BaseDir()
		if workDir == "" {
			var err error
			workDir, err = os.Getwd()
			if err != nil {
				return fmt.Errorf("failed getting current working directory due to %v", err)
			}
		}

		gateID := p.Config.ManifestID()
		if len(p.Config.Spec.AutoDiscovery.ScmId) > 0 {
			autodiscoveryScm, found = p.SCMs[p.Config.Spec.AutoDiscovery.ScmId]

			if found {
				if err := autodiscoveryScm.Handler.Checkout(); err != nil {
					log.Errorf("git checkout: %s", err)
				}
				workDir = autodiscoveryScm.Handler.GetDirectory()

				// A search can run the same manifest against several repositories and branches.
				branch, _, _ := autodiscoveryScm.Handler.GetBranches()
				gateID = fmt.Sprintf("%s/%q/%q", gateID, autodiscoveryScm.Handler.GetURL(), branch)
			}
		}

		/** Check for deprecated items **/
		if p.Config.Spec.AutoDiscovery.PullrequestId != "" {
			if p.Config.Spec.AutoDiscovery.ActionId != "" {
				return fmt.Errorf("the `autodiscovery.pullrequestid` and `autodiscovery.actionid` keywords are mutually exclusive. Please use only `autodiscovery.actionid` as `autodiscovery.pullrequestid` is deprecated")
			}

			log.Warningf("The `autodiscovery.pullrequestid` keyword is deprecated in favor of `autodiscovery.actionid`, please update this manifest. Updatecli will continue the execution while trying to translate `autodiscovery.pullrequestid` to `autodiscovery.actionid`.")

			p.Config.Spec.AutoDiscovery.ActionId = p.Config.Spec.AutoDiscovery.PullrequestId
			p.Config.Spec.AutoDiscovery.PullrequestId = ""
		}

		// Retrieve action spec if it exists
		if len(p.Config.Spec.AutoDiscovery.ActionId) > 0 {
			autodiscoveryAction, found = p.Actions[p.Config.Spec.AutoDiscovery.ActionId]

			if found {
				actionConfig = &autodiscoveryAction.Config
			}
		}

		c, err := autodiscovery.New(
			p.Config.Spec.AutoDiscovery, workDir)
		if err != nil {
			e.Pipelines[id].Report.Result = result.FAILURE
			log.Errorln(err)
			return err
		}

		errs := []error{}
		crawlerResults, err := c.Run(ctx)
		if err != nil {
			e.Pipelines[id].Report.Result = result.FAILURE
			log.Errorln(err)
			return err
		}

		totalManifests := 0
		for _, cr := range crawlerResults {
			totalManifests += len(cr.Manifests)
		}
		if totalManifests == 0 {
			log.Infof("nothing detected")
		}

		// groupedActionTitle returns the action title shared by pipelines grouped with "groupby: all".
		// It's computed once so that the fallback warning is shown once.
		var groupedTitle string
		groupedActionTitle := func() string {
			if groupedTitle != "" {
				return groupedTitle
			}
			/*
				Normally the config spec name should never be empty as it is a required field according the jsonschema spec
			*/
			groupedTitle = p.Config.Spec.Name
			if groupedTitle == "" {
				/*
					If Autodiscovery option "groupby" is set to "all" and if associated action title are set to "empty"
					then we want to be sure that the action title is not empty by using a generic title.
					Otherwise each pipeline generated by the autodiscovery will have a different title which will constantly update the pullrequest title.
				*/
				groupedTitle = "deps: bumping various version"
				log.Warningf("action title %q used by autodiscovery is empty, fallback to generic:\n\t=> %s",
					p.Config.Spec.AutoDiscovery.ActionId,
					groupedTitle)
			}
			return groupedTitle
		}

		generatedManifestIndex := 0
		for _, crawlerResult := range crawlerResults {
			variant := crawlerResult.Variant
			groupBy := variant.GroupBy

			for i := range crawlerResult.Manifests {
				manifest := config.Spec{}

				// We expected manifest generated by the autodiscovery to use the yaml syntax
				err = yaml.Unmarshal(crawlerResult.Manifests[i], &manifest)
				if err != nil {
					return err
				}

				// Propagate user defined labels to autodiscovery generated pipelines
				if len(p.Config.Spec.Labels) > 0 {
					for k, v := range p.Config.Spec.Labels {
						if manifest.Labels == nil {
							manifest.Labels = make(map[string]string)
						}

						if _, ok := manifest.Labels[k]; ok {
							log.Warningf("Label %q defined in autodiscovery pipeline %q is overwriting an existing label defined in the discovered pipeline %q",
								k,
								p.Config.Spec.Name,
								manifest.Name)
						}
						manifest.Labels[k] = v
					}
				}

				manifest.Labels = withAutodiscoveryLabels(manifest.Labels, p.Config.Spec.PipelineID, crawlerResult.Kind, variant, manifest.Name)

				if !config.IsMatchingLabel(manifest.Labels, e.Options.Labels) {
					log.Debugf("Generated pipeline %q labels %v did not match filter labels %v, skipping.", manifest.Name, manifest.Labels, e.Options.Labels)
					continue
				}

				basePipelineID := variantPipelineID(p.Config.Spec.PipelineID, crawlerResult.Kind, variant)

				switch groupBy {
				/*
					By default if "group by" is not set then we fallback to all
					which means that we generate a single pipeline for all discovered manifests
					The goal is to have a "safe" default behavior and to avoid to accidentally generate
					dozens pullrequests for a single updatecli run
				*/
				case autodiscovery.GROUPBYALL, "":
					manifest.PipelineID = basePipelineID
				case autodiscovery.GROUPBYINDIVIDUAL:
					hash := sha256.New()
					/*
						We need to generate an uniq ID per individual pipeline
						but we shouldn't use the manifest of a pipeline
						because it may change over pipeline execution
						such as different source version filter

						Starting the id with the autodiscovery pipelineid looks enough
						to avoid collision
					*/
					_, err := io.WriteString(hash, basePipelineID+"/"+manifest.Name)
					if err != nil {
						log.Errorln(err)
					}
					manifest.PipelineID = fmt.Sprintf("%x", hash.Sum(nil))
				}

				if manifest.ID == "" {
					manifest.ID = p.Config.Spec.ID
				}

				manifest.DependsOn = mergeManifestDependencies(manifest.DependsOn, p.Config.Spec.DependsOn)

				// Only add the scm if it is not already defined
				if len(manifest.SCMs) == 0 {
					manifest.SCMs = make(map[string]scm.Config)
				}

				autodiscoveryGeneratedSCMs := maps.Keys(manifest.SCMs)
				for scmId := range p.SCMs {
					// Copy the raw scm configuration, with its directory pinned against this
					// manifest's base directory: the generated manifest resolves its own
					// paths from workDir, which must not apply to these scms a second time.
					manifest.SCMs[scmId] = pipeline.PinScmDirectory(p.Config.Spec.SCMs[scmId], p.Config.BaseDir())
				}

				if actionConfig != nil {
					// Only initialize the action if it is not already defined
					if len(manifest.Actions) == 0 {
						manifest.Actions = make(map[string]action.Config)
					}
					manifest.Actions[p.Config.Spec.AutoDiscovery.ActionId] = generatedActionConfig(
						*actionConfig,
						manifest.Actions[p.Config.Spec.AutoDiscovery.ActionId],
						crawlerResult.Kind,
						variant,
						groupedActionTitle,
						manifest.Name,
					)
				}

				// Pipelines generated for different groups or tracks would otherwise share a name
				// in logs and reports, so the variant is added to it.
				// dependencyName keeps the name the crawler gave, which identifies the dependency.
				dependencyName := manifest.Name
				if suffix := variantTitleSuffix(crawlerResult.Kind, variant); suffix != "" && manifest.Name != "" {
					manifest.Name += " " + suffix
				}

				if manifest.Version != "" {
					manifest.Version = version.Version
				}

				newConfig := config.Config{
					Spec: manifest,
				}
				// A generated manifest has no file on disk, but the paths its crawler
				// produced are relative to workDir, so that is what it resolves from.
				newConfig.SetBaseDir(workDir)
				manifestFingerprint, err := autodiscoveryManifestFingerprint(newConfig.Spec, p.Config.Spec.PipelineID)
				if err != nil {
					return fmt.Errorf("computing autodiscovery manifest fingerprint for %q: %w", manifest.Name, err)
				}

				newConfig.SetManifestID(fmt.Sprintf("%s/autodiscovery/%s/%d/%s",
					p.Config.ManifestID(),
					crawlerResult.Kind,
					generatedManifestIndex,
					manifestFingerprint,
				))
				generatedManifestIndex++

				newPipeline := pipeline.Pipeline{}
				err = newPipeline.Init(&newConfig, e.Options.Pipeline)
				if err == nil {
					newPipeline.CrawlerKind = crawlerResult.Kind
					newPipeline.Gate = variantGate(gateID, crawlerResult.Kind, variant, groupBy, dependencyName)
				}

				// We must clone any scm generated by autodiscovery
				if len(autodiscoveryGeneratedSCMs) > 0 {
					hashes := []uint64{}
					wg := sync.WaitGroup{}
					channel := make(chan int, 20)
					defer wg.Wait()

					for _, id := range autodiscoveryGeneratedSCMs {
						s := newPipeline.SCMs[id]
						if s.Handler != nil {
							log.Debugf("scm %s generated by autodiscovery must be cloned in %s", id, s.Handler.GetDirectory())
							err = Clone(&s.Handler, channel, &hashes, &wg, e.failedSCMMap())
							if err != nil {
								log.Debugf("Error while cloning autodiscovery %s - %s", s.Handler.GetDirectory(), err)
							}
						}
					}
				}

				if err == nil {
					e.Pipelines = append(e.Pipelines, &newPipeline)
					e.configurations = append(e.configurations, &newConfig)
				} else {
					e.Pipelines[id].Report.Result = result.FAILURE
					// don't initially fail as init. of the pipeline still fails even with a successful validation
					err := fmt.Errorf("%q - %s", manifest.Name, err)
					errs = append(errs, err)
				}
				if len(errs) > 0 {
					e.Pipelines[id].Report.Result = result.FAILURE

					log.Errorf("Error(s) happened while generating Updatecli pipeline manifest")
					for i := range errs {
						log.Errorf("%v", errs[i])
					}
				}
			}
		}

		e.Pipelines[id].Report.Result = result.SUCCESS

	}

	if !enabled {
		log.Infof("disabled")
	}

	return nil
}

func autodiscoveryManifestFingerprint(manifest config.Spec, pipelineID string) (string, error) {
	sanitized := manifest

	if len(manifest.Sources) > 0 {
		sanitized.Sources = make(map[string]source.Config, len(manifest.Sources))
		for id, cfg := range manifest.Sources {
			reportConfig, err := resource.GetReportConfig(cfg.ResourceConfig)
			if err != nil {
				return "", fmt.Errorf("sanitizing source %q: %w", id, err)
			}

			sanitizedResourceConfig, ok := reportConfig.(resource.ResourceConfig)
			if !ok {
				return "", fmt.Errorf("unexpected report config type %T", reportConfig)
			}

			cfg.ResourceConfig = sanitizedResourceConfig
			sanitized.Sources[id] = cfg
		}
	}

	if len(manifest.Conditions) > 0 {
		sanitized.Conditions = make(map[string]condition.Config, len(manifest.Conditions))
		for id, cfg := range manifest.Conditions {
			reportConfig, err := resource.GetReportConfig(cfg.ResourceConfig)
			if err != nil {
				return "", fmt.Errorf("sanitizing condition %q: %w", id, err)
			}

			sanitizedResourceConfig, ok := reportConfig.(resource.ResourceConfig)
			if !ok {
				return "", fmt.Errorf("unexpected report config type %T", reportConfig)
			}

			cfg.ResourceConfig = sanitizedResourceConfig
			sanitized.Conditions[id] = cfg
		}
	}

	if len(manifest.Targets) > 0 {
		sanitized.Targets = make(map[string]target.Config, len(manifest.Targets))
		for id, cfg := range manifest.Targets {
			reportConfig, err := resource.GetReportConfig(cfg.ResourceConfig)
			if err != nil {
				return "", fmt.Errorf("sanitizing target %q: %w", id, err)
			}

			sanitizedResourceConfig, ok := reportConfig.(resource.ResourceConfig)
			if !ok {
				return "", fmt.Errorf("unexpected report config type %T", reportConfig)
			}

			cfg.ResourceConfig = sanitizedResourceConfig
			sanitized.Targets[id] = cfg
		}
	}

	if len(manifest.SCMs) > 0 {
		sanitized.SCMs = make(map[string]scm.Config, len(manifest.SCMs))
		for id, cfg := range manifest.SCMs {
			if cfg.Disabled || cfg.Spec == nil {
				cfg.Spec = nil
			} else if generatedSCM, err := scm.New(&cfg, pipelineID); err == nil && generatedSCM.Handler != nil {
				cfg.Spec = generatedSCM.Handler.Summary()
			} else {
				cfg.Spec = cfg.Kind
			}

			sanitized.SCMs[id] = cfg
		}
	}

	data, err := json.Marshal(sanitized)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}
