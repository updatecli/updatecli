package registry

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPolicyAnnotations(t *testing.T) {
	created := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	got := policyAnnotations(&PolicySpec{
		Authors:   []string{"Alice", "Bob"},
		Licenses:  []string{"MIT", "Apache-2.0"},
		Changelog: "https://example.com/CHANGELOG.md",
		Version:   "0.5.0",
	}, created)

	assert.Equal(t, map[string]string{
		"org.opencontainers.image.created":  "2026-12-22T10:00:00Z",
		"org.opencontainers.image.authors":  "Alice, Bob",
		"org.opencontainers.image.licenses": "MIT AND Apache-2.0",
		"org.opencontainers.image.version":  "0.5.0",
		"io.updatecli.policy.changelog":     "https://example.com/CHANGELOG.md",
	}, got)

	assert.NotContains(t, policyAnnotations(&PolicySpec{Version: "0.5.0"}, created), PolicyChangelogAnnotation)
}

func TestCreatedTime(t *testing.T) {
	t.Setenv(sourceDateEpochEnv, "1766397600")
	got, err := createdTime()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 12, 22, 10, 0, 0, 0, time.UTC), got)

	t.Setenv(sourceDateEpochEnv, "yesterday")
	_, err = createdTime()
	assert.Error(t, err)

	t.Setenv(sourceDateEpochEnv, "")
	got, err = createdTime()
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), got, time.Minute)
}

func TestLicenseExpression(t *testing.T) {
	testdata := map[string][]string{
		"":                                     nil,
		"Apache-2.0":                           {"Apache-2.0"},
		"MIT OR Apache-2.0":                    {"MIT OR Apache-2.0"},
		"MIT AND Apache-2.0":                   {"MIT", " Apache-2.0 ", ""},
		"(MIT OR Apache-2.0) AND BSD-3-Clause": {"MIT OR Apache-2.0", "BSD-3-Clause"},
	}

	for expected, licenses := range testdata {
		assert.Equal(t, expected, licenseExpression(licenses), licenses)
	}
}
