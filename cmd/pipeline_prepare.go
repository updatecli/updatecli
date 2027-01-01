package cmd

import (
	"os"

	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/engine/manifest"
	"github.com/updatecli/updatecli/pkg/core/log"

	"github.com/spf13/cobra"
)

var (
	pipelinePrepareCmd = &cobra.Command{
		Args:  cobra.MatchAll(cobra.MaximumNArgs(1)),
		Use:   "prepare NAME[:TAG|@DIGEST]",
		Short: "prepare run tasks needed for a run like `git clone`",
		Run: func(cmd *cobra.Command, args []string) {
			policyReferences = args
			err := getPolicyFilesFromRegistry()
			if err != nil {
				log.Errorf("command failed: %s", err)
				os.Exit(1)
			}

			e.Options.Manifests = append(e.Options.Manifests, manifest.Manifest{
				Manifests:    manifestFiles,
				Values:       valuesFiles,
				ValuesInline: valuesInline,
				Secrets:      secretsFiles,
			})

			e.Options.Pipeline.Target.Clean = prepareClean

			e.Options.ManifestOptions.RelativePaths = config.RelativePathBase(relativePaths)
			err = run("pipeline/prepare")
			if err != nil {
				log.Errorf("command failed: %s", err)
				os.Exit(1)
			}
		},
	}
)

func init() {
	pipelinePrepareCmd.Flags().StringArrayVarP(&manifestFiles, "config", "c", []string{}, "Sets config file or directory. By default, Updatecli looks for a file named 'updatecli.yaml' or a directory named 'updatecli.d'")
	pipelinePrepareCmd.Flags().StringArrayVarP(&valuesFiles, "values", "v", []string{}, "Sets values file uses for templating")
	pipelinePrepareCmd.Flags().StringArrayVarP(&valuesInline, "values-inline", "i", []string{}, "Sets inline values uses for templating, accepted valid json/yaml string")
	pipelinePrepareCmd.Flags().StringArrayVar(&secretsFiles, "secrets", []string{}, "Sets Sops secrets file uses for templating")
	pipelinePrepareCmd.Flags().BoolVar(&prepareClean, "clean", false, "Remove updatecli working directory like '--clean=true")
	pipelinePrepareCmd.Flags().BoolVar(&disableTLS, "disable-tls", false, "Disable TLS verification like '--disable-tls=true'")
	pipelinePrepareCmd.Flags().StringArrayVar(&pipelineIds, "pipeline-ids", []string{}, "Filter pipelines to apply by their pipeline IDs, accepted a comma separated list")
	pipelinePrepareCmd.Flags().StringArrayVar(&labels, "labels", []string{}, "Filter pipelines to apply by their labels, accepted as a comma separated list (key:value)")
	addIgnoreLabelsFlag(pipelinePrepareCmd, &ignoreLabels)
	addRelativePathsFlag(pipelinePrepareCmd, &relativePaths)

	pipelineCmd.AddCommand(pipelinePrepareCmd)
}
