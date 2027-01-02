package cmd

import (
	"github.com/spf13/cobra"
	"github.com/updatecli/updatecli/pkg/core/config"
)

// addDisableChangelogFlag registers the shared --disable-changelog flag on the
// provided command, using the value from UPDATECLI_DISABLE_CHANGELOG as the
// default when the flag is not explicitly passed.
func addDisableChangelogFlag(cmd *cobra.Command, dest *bool) {
	cmd.Flags().BoolVar(
		dest,
		"disable-changelog",
		getEnvBoolOrDefault(DisableChangelogEnvVar, false),
		"Disable changelog retrieval to avoid unnecessary requests (env: "+DisableChangelogEnvVar+")",
	)
}

// addValidateSchemaFlag registers the shared --validate-schema flag on the provided
// command, using the value from UPDATECLI_VALIDATE_SCHEMA as the default when the flag is
// not explicitly passed.
func addValidateSchemaFlag(cmd *cobra.Command, dest *bool) {
	cmd.Flags().BoolVar(
		dest,
		"validate-schema",
		getEnvBoolOrDefault(ValidateSchemaEnvVar, false),
		"Report manifest keys not matching the Updatecli schema as warnings (env: "+ValidateSchemaEnvVar+")",
	)
}

// addExportReportToYAMLFlag registers the shared --export-report-to-yaml flag on
// the provided command. Exporting is opt-in as it writes files to disk.
func addExportReportToYAMLFlag(cmd *cobra.Command, dest *bool) {
	cmd.Flags().BoolVar(
		dest,
		"export-report-to-yaml",
		false,
		"Export pipeline reports to YAML files",
	)
}

// addDisableUdashReportFlag registers the shared --disable-udash-report flag on
// the provided command. Publishing is opt-out as it only happens when a Udash
// endpoint is already configured.
func addDisableUdashReportFlag(cmd *cobra.Command, dest *bool) {
	cmd.Flags().BoolVar(
		dest,
		"disable-udash-report",
		false,
		"Disable publishing pipeline reports to Udash",
	)
}

// addIgnoreLabelsFlag registers the shared --ignore-labels flag.
func addIgnoreLabelsFlag(cmd *cobra.Command, dest *[]string) {
	cmd.Flags().StringArrayVar(
		dest,
		"ignore-labels",
		[]string{},
		"Skip pipelines matching all listed labels (comma-separated key:value pairs or keys)",
	)
}

// udashAPIURL selects which of the credentials stored by `updatecli udash login`
// to publish with, by API URL. It is empty when the default one should be used.
var udashAPIURL string

// addUdashAPIURLFlag registers the shared --udash-api-url flag on the provided command.
func addUdashAPIURLFlag(cmd *cobra.Command) {
	cmd.Flags().StringVar(
		&udashAPIURL,
		"udash-api-url",
		"",
		"Udash API URL selecting which service stored by udash login receives pipeline reports",
	)
}

// addRelativePathsFlag registers the shared --relative-paths flag on the provided command,
// using the value from UPDATECLI_RELATIVE_PATHS as the default when the flag is not
// explicitly passed. A manifest declaring "relativepaths" overrides it.
func addRelativePathsFlag(cmd *cobra.Command, dest *string) {
	cmd.Flags().StringVar(
		dest,
		"relative-paths",
		getEnvStringOrDefault(RelativePathsEnvVar, string(config.RelativePathBaseWorkingDirectory)),
		"What the relative paths of a manifest resolve against: \"workingdirectory\" or \"manifest\" (env: "+RelativePathsEnvVar+")",
	)
}
