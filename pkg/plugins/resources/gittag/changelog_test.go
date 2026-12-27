package gittag

import (
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/gitlog/gitlogtest"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// newRepository creates four commits, the first tagged v1.0.0 and the last v1.1.0, and returns
// the directory and the commit hashes, oldest first.
func newRepository(t *testing.T) (string, []string) {
	t.Helper()

	directory, hashes := gitlogtest.NewRepository(t, 4)
	repository, err := git.PlainOpen(directory)
	require.NoError(t, err)

	_, err = repository.CreateTag("v1.0.0", plumbing.NewHash(hashes[0]), nil)
	require.NoError(t, err)
	_, err = repository.CreateTag("v1.1.0", plumbing.NewHash(hashes[3]), &git.CreateTagOptions{
		Message: "annotated",
		Tagger:  &object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: time.Now()},
	})
	require.NoError(t, err)
	// This tag of the third commit is named after the hash of the first one.
	_, err = repository.CreateTag(hashes[0][:7], plumbing.NewHash(hashes[2]), nil)
	require.NoError(t, err)

	return directory, hashes
}

// runSource runs the source, then returns the fresh resource the pipeline builds for the changelog.
func runSource(t *testing.T, spec Spec) *GitTag {
	t.Helper()

	source, err := New(spec)
	require.NoError(t, err)
	require.NoError(t, source.Source(t.Context(), pathresolver.Resolver{}, &result.Source{}))

	fresh, err := New(spec)
	require.NoError(t, err)
	return fresh
}

func TestChangelog(t *testing.T) {
	const repoURL = "https://git.example.com/updatecli-test/tag.git"
	const githubURL = "https://github.com/updatecli-test/tag.git"
	directory, hashes := newRepository(t)
	gitlogtest.Install(t, directory)

	commits := &result.Changelogs{{
		Title: "v1.1.0",
		Body: strings.Join([]string{
			hashes[3][:7] + " commit 3",
			hashes[2][:7] + " commit 2",
			hashes[1][:7] + " commit 1",
		}, "\n"),
	}}

	tests := []struct {
		name     string
		spec     Spec
		from, to string
		want     *result.Changelogs
	}{
		{name: "between two tags", spec: Spec{URL: repoURL}, from: "v1.0.0", to: "v1.1.0", want: commits},
		{name: "old version without its v prefix", spec: Spec{URL: repoURL}, from: "1.0.0", to: "v1.1.0", want: commits},
		{
			name: "tag hashes",
			spec: Spec{URL: repoURL, Key: "hash"},
			from: hashes[0],
			to:   hashes[3],
			want: &result.Changelogs{{Title: hashes[3], Body: (*commits)[0].Body}},
		},
		{
			name: "tag named like a commit hash",
			spec: Spec{URL: repoURL},
			from: "v1.0.0",
			to:   hashes[0][:7],
			want: &result.Changelogs{{Title: hashes[0][:7], Body: hashes[2][:7] + " commit 2\n" + hashes[1][:7] + " commit 1"}},
		},
		{name: "local repository url", spec: Spec{URL: directory}, from: "v1.0.0", to: "v1.1.0", want: commits},
		{name: "same tag", spec: Spec{URL: githubURL}, from: "v1.1.0", to: "v1.1.0"},
		{name: "same tag without its v prefix", spec: Spec{URL: githubURL}, from: "1.1.0", to: "v1.1.0"},
		{name: "same hash, abbreviated", spec: Spec{URL: githubURL, Key: "hash"}, from: hashes[3][:7], to: hashes[3]},
		{name: "unknown previous version", spec: Spec{URL: githubURL}, from: "unknown", to: "v1.1.0"},
		{name: "unknown previous hash", spec: Spec{URL: githubURL, Key: "hash"}, from: "unknown", to: hashes[3]},
		{name: "version matching a commit hash by accident", spec: Spec{URL: repoURL}, from: hashes[1][:4], to: "v1.1.0"},
		{name: "commit hash instead of a tag", spec: Spec{URL: repoURL}, from: hashes[1], to: "v1.1.0"},
		{name: "too short to be a hash", spec: Spec{URL: repoURL, Key: "hash"}, from: hashes[1][:4], to: hashes[3]},
		{name: "local path is not supported", spec: Spec{Path: directory}, from: "v1.0.0", to: "v1.1.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, runSource(t, tt.spec).Changelog(tt.from, tt.to))
		})
	}
}

func TestChangelogMonorepoTags(t *testing.T) {
	directory, hashes := gitlogtest.NewRepository(t, 2)
	repository, err := git.PlainOpen(directory)
	require.NoError(t, err)
	for i, tag := range []string{"@scope/pkg@1.0.0", "@scope/pkg@1.1.0"} {
		_, err = repository.CreateTag(tag, plumbing.NewHash(hashes[i]), nil)
		require.NoError(t, err)
	}
	gitlogtest.Install(t, directory)

	gt := runSource(t, Spec{URL: "https://git.example.com/updatecli-test/monorepo.git"})
	assert.Equal(t,
		&result.Changelogs{{Title: "@scope/pkg@1.1.0", Body: hashes[1][:7] + " commit 1"}},
		gt.Changelog("@scope/pkg@1.0.0", "@scope/pkg@1.1.0"))
}

func TestChangelogReadsLocalClone(t *testing.T) {
	const repoURL = "https://git.example.com/updatecli-test/clone.git"
	directory, _ := newRepository(t)
	forge := gitlogtest.Install(t, directory)

	gt := runSource(t, Spec{URL: repoURL})
	gitlogtest.AssertReadsLocalClone(t, forge, repoURL, func() *result.Changelogs {
		return gt.Changelog("v1.0.0", "v1.1.0")
	})
}

func TestChangelogLsRemote(t *testing.T) {
	const link = "https://github.com/updatecli-test/tag/compare/v1.0.0...v1.1.0"
	lsRemote := true

	directory, _ := newRepository(t)
	forge := gitlogtest.Install(t, directory)
	forge.Private = true

	tests := []struct {
		name         string
		spec         Spec
		from         string
		want         *result.Changelogs
		wantRequests int
	}{
		{
			name:         "only links to the comparison page",
			spec:         Spec{URL: "https://github.com/updatecli-test/tag.git", Username: "user", Password: "token"},
			want:         &result.Changelogs{{Title: "v1.1.0", Body: "Compare: " + link, URL: link}},
			wantRequests: 1,
		},
		{
			name:         "unknown previous version",
			spec:         Spec{URL: "https://github.com/updatecli-test/tag.git", Username: "user", Password: "token"},
			from:         "unknown",
			wantRequests: 1,
		},
		{name: "tags can't be listed", spec: Spec{URL: "https://github.com/updatecli-test/tag.git"}, wantRequests: 1},
		{name: "no comparison page", spec: Spec{URL: "https://git.example.com/updatecli-test/tag.git", Username: "user", Password: "token"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.spec.LsRemote = &lsRemote
			if tt.from == "" {
				tt.from = "1.0.0"
			}
			gt, err := New(tt.spec)
			require.NoError(t, err)

			forge.Requests = 0
			assert.Equal(t, tt.want, gt.Changelog(tt.from, "v1.1.0"))
			assert.Equal(t, tt.wantRequests, forge.Requests)
		})
	}
}

func TestSourceURLOverridesPath(t *testing.T) {
	directory, _ := newRepository(t)
	gitlogtest.Install(t, directory)

	other, hashes := gitlogtest.NewRepository(t, 1)
	repository, err := git.PlainOpen(other)
	require.NoError(t, err)
	_, err = repository.CreateTag("v9.0.0", plumbing.NewHash(hashes[0]), nil)
	require.NoError(t, err)

	gt, err := New(Spec{URL: "https://git.example.com/updatecli-test/tag.git", Path: other})
	require.NoError(t, err)

	got := result.Source{}
	require.NoError(t, gt.Source(t.Context(), pathresolver.Resolver{}, &got))
	assert.Equal(t, "v1.1.0", got.Information)
}
