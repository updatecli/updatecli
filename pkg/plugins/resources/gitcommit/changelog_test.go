package gitcommit

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/gitlog/gitlogtest"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// runSource runs the source, then returns the fresh resource the pipeline builds for the changelog.
func runSource(t *testing.T, spec Spec) *GitCommit {
	t.Helper()

	source, err := New(spec)
	require.NoError(t, err)
	require.NoError(t, source.Source(t.Context(), pathresolver.Resolver{}, &result.Source{}))

	fresh, err := New(spec)
	require.NoError(t, err)
	return fresh
}

func TestChangelog(t *testing.T) {
	const repoURL = "https://git.example.com/updatecli-test/commit.git"
	const githubURL = "https://github.com/updatecli-test/commit.git"
	directory, hashes := gitlogtest.NewRepository(t, 4)
	gitlogtest.Install(t, directory)
	latest := &result.Changelogs{{Title: hashes[3], Body: hashes[3][:7] + " commit 3"}}

	tests := []struct {
		name     string
		spec     Spec
		from, to string
		want     *result.Changelogs
	}{
		{
			name: "commits between two hashes, newest first",
			spec: Spec{URL: repoURL},
			from: hashes[0],
			to:   hashes[3],
			want: &result.Changelogs{{
				Title: hashes[3],
				Body: strings.Join([]string{
					hashes[3][:7] + " commit 3",
					hashes[2][:7] + " commit 2",
					hashes[1][:7] + " commit 1",
				}, "\n"),
			}},
		},
		{name: "local repository url", spec: Spec{URL: directory}, from: hashes[2], to: hashes[3], want: latest},
		{name: "same hash", spec: Spec{URL: githubURL}, from: hashes[3], to: hashes[3]},
		{name: "same hash, abbreviated", spec: Spec{URL: githubURL}, from: hashes[3][:7], to: hashes[3]},
		{name: "unknown old hash", spec: Spec{URL: repoURL}, from: "0123456789abcdef0123456789abcdef01234567", to: hashes[3]},
		{name: "unknown previous version", spec: Spec{URL: githubURL}, from: "unknown", to: hashes[3]},
		{name: "too short to be a hash", spec: Spec{URL: repoURL}, from: hashes[0][:4], to: hashes[3]},
		{name: "local path is not supported", spec: Spec{Path: directory}, from: hashes[0], to: hashes[3]},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, runSource(t, tt.spec).Changelog(tt.from, tt.to))
		})
	}
}

func TestChangelogReadsLocalClone(t *testing.T) {
	const repoURL = "https://git.example.com/updatecli-test/clone.git"
	directory, hashes := gitlogtest.NewRepository(t, 2)
	forge := gitlogtest.Install(t, directory)

	gc := runSource(t, Spec{URL: repoURL})
	gitlogtest.AssertReadsLocalClone(t, forge, repoURL, func() *result.Changelogs {
		return gc.Changelog(hashes[0], hashes[1])
	})
}
