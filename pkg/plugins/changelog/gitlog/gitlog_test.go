package gitlog

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

func TestChangelog(t *testing.T) {
	commits := []gitgeneric.CommitSummary{
		{Hash: "79bc13cf28948198cce3cb4cf594770e187282b6", Subject: "second"},
		{Hash: "a7081cb0000000000000000000000000000000000", Subject: "first"},
	}

	tests := []struct {
		name     string
		commits  []gitgeneric.CommitSummary
		repoURL  string
		from, to string
		want     *result.Changelogs
	}{
		{
			name:    "commits and compare link",
			commits: commits,
			repoURL: "https://github.com/owner/repo.git",
			from:    "v1.0.0",
			to:      "v1.1.0",
			want: &result.Changelogs{{
				Title: "v1.1.0",
				Body:  "79bc13c second\na7081cb first\n\nCompare: https://github.com/owner/repo/compare/v1.0.0...v1.1.0",
				URL:   "https://github.com/owner/repo/compare/v1.0.0...v1.1.0",
			}},
		},
		{
			name:    "commits only",
			commits: commits,
			repoURL: "https://git.example.com/owner/repo.git",
			from:    "v1.0.0",
			to:      "v1.1.0",
			want:    &result.Changelogs{{Title: "v1.1.0", Body: "79bc13c second\na7081cb first"}},
		},
		{
			name:    "compare link only",
			repoURL: "https://github.com/owner/repo.git",
			from:    "v1.0.0",
			to:      "v1.1.0",
			want: &result.Changelogs{{
				Title: "v1.1.0",
				Body:  "Compare: https://github.com/owner/repo/compare/v1.0.0...v1.1.0",
				URL:   "https://github.com/owner/repo/compare/v1.0.0...v1.1.0",
			}},
		},
		{name: "nothing", repoURL: "https://git.example.com/owner/repo.git", from: "v1.0.0", to: "v1.1.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Changelog(tt.commits, tt.repoURL, tt.from, tt.to))
		})
	}
}

func TestChangelogCapsTheCommitList(t *testing.T) {
	commits := make([]gitgeneric.CommitSummary, maxCommits+2)
	for i := range commits {
		commits[i] = gitgeneric.CommitSummary{Hash: fmt.Sprintf("%040d", i), Subject: fmt.Sprintf("commit %d", i)}
	}

	got := Changelog(commits, "", "a", "b")
	require.NotNil(t, got)

	lines := strings.Split((*got)[0].Body, "\n")
	require.Len(t, lines, maxCommits+1)
	assert.Equal(t, "0000000 commit 0", lines[0])
	assert.Equal(t, "... and 2 more commits", lines[maxCommits])
}

func TestCompareURL(t *testing.T) {
	const from, to = "1d3cb37aaaa", "79bc13cbbbb"

	tests := []struct {
		name     string
		repoURL  string
		from, to string
		want     string
	}{
		{name: "GitHub https", repoURL: "https://github.com/owner/repo.git", want: "https://github.com/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "GitHub scp-like", repoURL: "git@github.com:owner/repo.git", want: "https://github.com/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "GitHub with credentials", repoURL: "https://user:token@github.com/owner/repo", want: "https://github.com/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "GitLab subgroup", repoURL: "https://gitlab.com/group/sub/project.git", want: "https://gitlab.com/group/sub/project/-/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "Codeberg https", repoURL: "https://codeberg.org/owner/repo.git", want: "https://codeberg.org/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "Codeberg scp-like", repoURL: "git@codeberg.org:owner/repo.git", want: "https://codeberg.org/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "Codeberg ssh", repoURL: "ssh://git@codeberg.org/owner/repo.git", want: "https://codeberg.org/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "Codeberg with credentials", repoURL: "https://user:token@codeberg.org/owner/repo", want: "https://codeberg.org/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "gitea.com https", repoURL: "https://gitea.com/owner/repo.git", want: "https://gitea.com/owner/repo/compare/1d3cb37aaaa...79bc13cbbbb"},
		{name: "lookalike host", repoURL: "https://codeberg.org.example.com/owner/repo.git"},
		{name: "tags", repoURL: "https://github.com/updatecli/updatecli.git", from: "v0.1.0", to: "release/v0.2.0+build.1", want: "https://github.com/updatecli/updatecli/compare/v0.1.0...release/v0.2.0+build.1"},
		{name: "escaped tags", repoURL: "https://github.com/owner/repo.git", from: "v1!", to: "release/β#2", want: "https://github.com/owner/repo/compare/v1%21...release/%CE%B2%232"},
		{name: "other owner", repoURL: "https://github.com/owner/repo.git", from: "someone:main", to: to},
		{name: "path traversal", repoURL: "https://github.com/owner/repo.git", from: "v1/../../x", to: to},
		{name: "query", repoURL: "https://github.com/owner/repo.git", from: "v1?x=1", to: to},
		{name: "self-hosted", repoURL: "https://git.example.com/owner/repo.git"},
		{name: "local path", repoURL: "/tmp/repo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.from == "" {
				tt.from, tt.to = from, to
			}
			assert.Equal(t, tt.want, compareURL(tt.repoURL, tt.from, tt.to))
		})
	}
}

func TestIsCommitHash(t *testing.T) {
	tests := map[string]bool{
		"79bc13cf28948198cce3cb4cf594770e187282b6": true,
		"79bc13c": true,
		"79bc13":  false,
		"398":     false,
		"unknown": false,
		"v1.0.0":  false,
		"":        false,
		"79bc13cf28948198cce3cb4cf594770e187282b6a": false,
	}
	for version, want := range tests {
		t.Run(version, func(t *testing.T) {
			assert.Equal(t, want, IsCommitHash(version))
		})
	}
}
