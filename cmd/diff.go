package cmd

import (
	"os"

	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/engine/manifest"
	"github.com/updatecli/updatecli/pkg/core/log"

	"github.com/spf13/cobra"
)

var (
	diffClean bool

	diffCmd = &cobra.Command{
		Args:  cobra.MatchAll(cobra.MaximumNArgs(1)),
		Use:   "diff NAME[:TAG|@DIGEST]",
		Short: "**Deprecated in favor of updatecli pipeline diff** diff shows changes",
		Run: func(cmd *cobra.Command, args []string) {
			policyReferences = args
			err := getPolicyFilesFromRegistry()
			if err != nil {
				log.Errorf("command failed: %s", err)
				os.Exit(1)
			}

			e.Options.Manifests = append(e.Options.Manifests, manifest.Manifest{
				Manifests:    manifestFiles,
				Secrets:      secretsFiles,
				Values:       valuesFiles,
				ValuesInline: valuesInline,
			})

			e.Options.Pipeline.Target.Commit = false
			e.Options.Pipeline.Target.Push = false
			e.Options.Pipeline.Target.Clean = diffClean
			e.Options.Pipeline.Target.DryRun = true
			e.Options.Pipeline.DisableChangelog = disableChangelog
			e.Options.Pipeline.VulnerabilityScan = vulnerabilityScan
			e.Options.Config.ValidateSchema = validateSchema
			e.Options.ManifestOptions.RelativePaths = config.RelativePathBase(relativePaths)

			log.Warningln("Deprecated command, please instead use `updatecli pipeline diff`")

			err = run("diff")
			if err != nil {
				log.Errorf("command failed: %s", err)
				os.Exit(1)
			}
		},
	}
)

func init() {
	diffCmd.Flags().StringArrayVarP(&manifestFiles, "config", "c", []string{}, "Sets config file or directory. By default, Updatecli looks for a file named 'updatecli.yaml' or a directory named 'updatecli.d'")
	addUdashAPIURLFlag(diffCmd)
	diffCmd.Flags().StringArrayVarP(&valuesFiles, "values", "v", []string{}, "Sets values file uses for templating")
	diffCmd.Flags().StringArrayVarP(&valuesInline, "values-inline", "i", []string{}, "Sets inline values uses for templating, accepted valid json/yaml string")
	diffCmd.Flags().StringArrayVar(&secretsFiles, "secrets", []string{}, "Sets Sops secrets file uses for templating")
	diffCmd.Flags().BoolVar(&diffClean, "clean", false, "Remove updatecli working directory like '--clean=true'")
	diffCmd.Flags().BoolVar(&disableTLS, "disable-tls", false, "Disable TLS verification like '--disable-tls=true'")
	diffCmd.Flags().StringArrayVar(&pipelineIds, "pipeline-ids", []string{}, "Filter pipelines to apply by their pipeline IDs, accepted a comma separated list")
	diffCmd.Flags().StringArrayVar(&labels, "labels", []string{}, "Filter pipelines to apply by their labels, accepted as a comma separated list (key:value)")

	addDisableChangelogFlag(diffCmd, &disableChangelog)
	addVulnerabilityScanFlag(diffCmd, &vulnerabilityScan)
	addValidateSchemaFlag(diffCmd, &validateSchema)
	addRelativePathsFlag(diffCmd, &relativePaths)
	addLocalCheckoutFlag(diffCmd)
	addExportReportToYAMLFlag(diffCmd, &exportReportToYAML)
	addDisableUdashReportFlag(diffCmd, &disableUdashReport)
}
