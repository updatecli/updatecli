package release

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
)

func TestChangelog(t *testing.T) {
	server, pages := newPaginatedReleaseServer(t, [][]string{
		{
			`{"tag_name":"v2.0.0","description":"Next","_links":{"self":"https://gitlab.example.com/app/-/releases/v2.0.0"}}`,
			`{"tag_name":"v1.9.0","upcoming_release":true}`,
		},
		{
			`{"tag_name":"v1.1.0","description":"Fix","released_at":"2026-01-02T03:04:05Z"}`,
			`{"tag_name":"v1.0.0","description":"Already installed"}`,
		},
	})
	defer server.Close()

	got := newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.0.0", "2.0.0")
	require.NotNil(t, got)
	assert.Equal(t, result.Changelogs{
		{Title: "v2.0.0", Body: "Next", URL: "https://gitlab.example.com/app/-/releases/v2.0.0"},
		{Title: "v1.1.0", Body: "Fix", PublishedAt: "2026-01-02 03:04:05 +0000 UTC"},
	}, *got)
	assert.Equal(t, []int64{1, 2}, *pages)
}
