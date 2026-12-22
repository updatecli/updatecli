package registry

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPolicyAnnotations(t *testing.T) {
	created := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	got := policyAnnotations(&PolicySpec{
		Authors:   []string{"Alice", "Bob"},
		Changelog: "https://example.com/CHANGELOG.md",
		Version:   "0.5.0",
	}, created)

	assert.Equal(t, map[string]string{
		"org.opencontainers.image.created": "2026-12-22T10:00:00Z",
		"org.opencontainers.image.authors": "Alice, Bob",
		"org.opencontainers.image.version": "0.5.0",
		"io.updatecli.policy.changelog":    "https://example.com/CHANGELOG.md",
	}, got)

	assert.NotContains(t, policyAnnotations(&PolicySpec{Version: "0.5.0"}, created), PolicyChangelogAnnotation)
}
