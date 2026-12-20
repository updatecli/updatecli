package release

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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

func TestChangelogReadsEveryPageForSemverRanges(t *testing.T) {
	// A maintained 1.x branch: 1.9.5 was published after 2.0.0, so publication
	// order puts 2.0.0 on a later page than both ends of the range.
	server, pages := newPaginatedReleaseServer(t, [][]string{
		{`{"tag_name":"v2.1.0","description":"Latest"}`, `{"tag_name":"v1.9.5","description":"Backport"}`},
		{`{"tag_name":"v2.0.0","description":"Breaking"}`, `{"tag_name":"v1.9.0"}`},
	})
	defer server.Close()

	got := newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.9.5", "2.1.0")
	require.NotNil(t, got)
	assert.Equal(t, result.Changelogs{
		{Title: "v2.1.0", Body: "Latest"},
		{Title: "v2.0.0", Body: "Breaking"},
	}, *got)
	assert.Equal(t, []int64{1, 2}, *pages)
}

func TestChangelogSharesReleasesAcrossResources(t *testing.T) {
	server, pages := newPaginatedReleaseServer(t, [][]string{
		{`{"tag_name":"v3.0.0"}`, `{"tag_name":"v2.0.0","description":"Next"}`, `{"tag_name":"v1.0.0"}`},
	})
	defer server.Close()

	// Each target builds its own resource, and each may ask for a different range.
	first := newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.0.0", "2.0.0")
	second := newReleaseResource(t, server.URL, age.Spec{}).Changelog("2.0.0", "3.0.0")
	require.NotNil(t, first)
	require.NotNil(t, second)
	assert.Equal(t, result.Changelogs{{Title: "v2.0.0", Body: "Next"}}, *first)
	assert.Equal(t, result.Changelogs{{Title: "v3.0.0"}}, *second)
	assert.Equal(t, []int64{1}, *pages, "the releases should be listed once")
}

func TestChangelogRefetchesOnceWhenToIsMissing(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			fmt.Fprint(w, `[{"tag_name":"v1.0.0"}]`)
			return
		}
		// v2.0.0 was published after the cache was filled.
		fmt.Fprint(w, `[{"tag_name":"v2.0.0","description":"Next"},{"tag_name":"v1.0.0"}]`)
	}))
	defer server.Close()

	assert.NotNil(t, newReleaseResource(t, server.URL, age.Spec{}).Changelog("", "1.0.0"))
	got := newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.0.0", "2.0.0")
	require.NotNil(t, got)
	assert.Equal(t, result.Changelogs{{Title: "v2.0.0", Body: "Next"}}, *got)
	assert.Equal(t, int32(2), calls.Load())

	// A tag that is still missing after the refetch is not fetched again.
	assert.Nil(t, newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.0.0", "9.9.9"))
	assert.Nil(t, newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.0.0", "9.9.9"))
	assert.Equal(t, int32(3), calls.Load())
}

func TestChangelogFailureIsCached(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	// A project that cannot be listed is not requested again for every target.
	assert.Nil(t, newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.0.0", "2.0.0"))
	assert.Nil(t, newReleaseResource(t, server.URL, age.Spec{}).Changelog("1.0.0", "2.0.0"))
	assert.Equal(t, int32(1), calls.Load())
}
