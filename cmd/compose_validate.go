package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/engine"
	"github.com/updatecli/updatecli/pkg/core/log"
)

var (
	composeValidateStrict           bool
	composeValidateComposeOnly      bool
	composeValidateOnlyPolicyIDs    []string
	composeValidateIgnoredPolicyIDs []string

	composeValidateCmd = &cobra.Command{
		Use:   "validate",
		Short: "validate a compose file and the manifests of its policies",
		Long: `validate checks a compose file and every compose file it includes. Unknown keys and
missing files are errors. A missing name, an empty policy or a policy id used twice are
warnings, which fail the command only with '--strict'.

It then pulls the policies and validates their manifests like 'updatecli manifest validate'.
Use '--compose-only' to check the compose files alone, without registry access.`,
		Run: func(cmd *cobra.Command, args []string) {
			e.Options.Config.DisableTemplating = composeCmdDisableTemplating
			e.Options.ManifestOptions.RelativePaths = config.RelativePathBase(relativePaths)

			err := run("compose/validate")
			if err != nil {
				log.Errorf("command failed: %s", err)
				os.Exit(1)
			}
		},
	}
)

// composeValidateOptions returns the options of the compose validate command.
func composeValidateOptions() engine.ComposeValidateOptions {
	return engine.ComposeValidateOptions{
		File:             composeCmdFile,
		Strict:           composeValidateStrict,
		ComposeOnly:      composeValidateComposeOnly,
		DisableTLS:       disableTLS,
		OnlyPolicyIDs:    parseParametersList(composeValidateOnlyPolicyIDs),
		IgnoredPolicyIDs: parseParametersList(composeValidateIgnoredPolicyIDs),
	}
}

func init() {
	composeValidateCmd.Flags().StringVarP(&composeCmdFile, "file", "f", composeDefaultCmdFile, "Define the Updatecli compose file name")
	composeValidateCmd.Flags().BoolVar(&composeValidateStrict, "strict", false, "Report warnings as errors")
	composeValidateCmd.Flags().BoolVar(&composeValidateComposeOnly, "compose-only", false, "Validate the compose files only, without pulling policies or validating their manifests")
	composeValidateCmd.Flags().BoolVar(&composeCmdDisableTemplating, "disable-templating", false, "Disable manifest templating")
	composeValidateCmd.Flags().BoolVar(&disableTLS, "disable-tls", false, "Disable TLS verification like '--disable-tls=true'")
	composeValidateCmd.Flags().StringArrayVar(&composeValidateOnlyPolicyIDs, "only-policy-ids", []string{}, "Filter policies to validate by their policy IDs, accepted as a comma separated list")
	composeValidateCmd.Flags().StringArrayVar(&composeValidateIgnoredPolicyIDs, "ignored-policy-ids", []string{}, "Filter policies to ignore by their policy IDs, accepted as a comma separated list")
	addRelativePathsFlag(composeValidateCmd, &relativePaths)

	composeCmd.AddCommand(composeValidateCmd)
}
