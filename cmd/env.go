package cmd

import (
	"os"
	"strconv"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
)

const DisableChangelogEnvVar = "UPDATECLI_DISABLE_CHANGELOG"

const VulnerabilityScanEnvVar = "UPDATECLI_VULNERABILITY_SCAN"

const DisableVersionCheckEnvVar = "UPDATECLI_DISABLE_VERSION_CHECK"

const ValidateSchemaEnvVar = "UPDATECLI_VALIDATE_SCHEMA"

const RelativePathsEnvVar = "UPDATECLI_RELATIVE_PATHS"

// getEnvBoolOrDefault reads a boolean environment variable.
// It returns defaultValue when the variable is unset or invalid.
func getEnvBoolOrDefault(envVar string, defaultValue bool) bool {
	value, ok := os.LookupEnv(envVar)
	if !ok {
		return defaultValue
	}

	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		log.Debugf(
			"invalid boolean value for environment variable %q: %q, defaulting to %t",
			envVar,
			value,
			defaultValue,
		)
		return defaultValue
	}

	return parsed
}

// getEnvStringOrDefault reads a string environment variable.
// It returns defaultValue when the variable is unset or empty.
func getEnvStringOrDefault(envVar string, defaultValue string) string {
	value, ok := os.LookupEnv(envVar)
	if !ok {
		return defaultValue
	}

	value = strings.TrimSpace(value)
	if value == "" {
		return defaultValue
	}

	return value
}
