package scm

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/scms/stash"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

// urlScm is an scm handler only describing its repository.
type urlScm struct {
	ScmHandler
	url string
}

func (u urlScm) GetURL() string { return u.url }

func (u urlScm) GetBranches() (string, string, string) { return "main", "updatecli_main", "main" }

func (u urlScm) Summary() string { return u.url }

func TestRepositoryKey(t *testing.T) {
	for _, url := range []string{
		"https://github.com/updatecli/updatecli.git",
		"https://github.com/updatecli/updatecli",
		"https://github.com/updatecli/updatecli/",
		"https://user:token@github.com/updatecli/updatecli.git",
		"http://GitHub.com/Updatecli/Updatecli",
		"git@github.com:updatecli/updatecli.git",
		"ssh://git@github.com:22/updatecli/updatecli.git",
		"ssh://git@github.com/updatecli/updatecli",
	} {
		assert.Equal(t, "github.com/updatecli/updatecli", repositoryKey(url), url)
	}

	assert.NotEqual(t, repositoryKey("https://github.com/updatecli/updatecli.git"), repositoryKey("https://github.com/olblak/updatecli.git"), "another owner")
	assert.NotEqual(t, repositoryKey("https://github.com/updatecli/updatecli.git"), repositoryKey("https://gitlab.com/updatecli/updatecli.git"), "another host")
	assert.Empty(t, repositoryKey(""))
	assert.Empty(t, repositoryKey("  "))

	for _, url := range []string{
		"https://dev.azure.com/org/project/_git/repo",
		"https://org@dev.azure.com/org/project/_git/repo",
		"git@ssh.dev.azure.com:v3/org/project/repo",
	} {
		assert.Equal(t, "dev.azure.com/org/project/repo", repositoryKey(url), url)
	}

	assert.Equal(t, "gitlab.com/acme/scm/tools/repo", repositoryKey("git@gitlab.com:acme/scm/tools/repo.git"),
		"a nested path keeps all its segments, even a group named scm")
}

func TestStashKey(t *testing.T) {
	for _, url := range []string{
		"https://bitbucket.example.com/scm/project/repo.git",
		"https://bitbucket.example.com/bitbucket/scm/project/repo.git",
		"ssh://git@bitbucket.example.com:7999/project/repo.git",
	} {
		assert.Equal(t, "bitbucket.example.com/project/repo", stashKey(repositoryKey(url)), url)
	}
}

// TestLocalCheckoutMatchStash checks that a stash scm matches its ssh remote, while a group
// named "scm" on another host never shortens the repository path.
func TestLocalCheckoutMatchStash(t *testing.T) {
	checkout, err := NewLocalCheckout("/repo", gitgeneric.MockGit{Remotes: map[string]string{
		"origin": "ssh://git@bitbucket.example.com:7999/project/repo.git",
		"gitlab": "https://gitlab.com/tools/repo.git",
	}})
	require.NoError(t, err)

	bitbucket, err := stash.New(map[string]interface{}{
		"url":        "https://bitbucket.example.com/bitbucket",
		"owner":      "project",
		"repository": "repo",
		"token":      "token",
	}, "pipeline-id")
	require.NoError(t, err)

	remote, ok := checkout.Match(bitbucket)
	assert.True(t, ok, "the https url of a stash scm matches its ssh remote")
	assert.Equal(t, "origin", remote)

	remote, ok = checkout.Match(checkout.Wrap(bitbucket))
	assert.True(t, ok, "once read from the local checkout too")
	assert.Equal(t, "origin", remote)

	_, ok = checkout.Match(urlScm{url: "https://gitlab.com/acme/scm/tools/repo.git"})
	assert.False(t, ok, "a GitLab group named scm is another repository")
}

func TestNewLocalCheckout(t *testing.T) {
	t.Run("no remote", func(t *testing.T) {
		_, err := NewLocalCheckout("/repo", gitgeneric.MockGit{Remotes: map[string]string{}})
		assert.ErrorContains(t, err, "has no remote")
	})

	t.Run("remotes unreadable", func(t *testing.T) {
		_, err := NewLocalCheckout("/repo", gitgeneric.MockGit{Err: errors.New("boom")})
		assert.ErrorContains(t, err, "boom")
	})
}

func TestLocalCheckoutMatch(t *testing.T) {
	checkout, err := NewLocalCheckout("/repo", gitgeneric.MockGit{Remotes: map[string]string{
		"origin":   "git@github.com:olblak/updatecli.git",
		"upstream": "https://github.com/updatecli/updatecli.git",
		"mirror":   "https://github.com/updatecli/updatecli",
	}})
	require.NoError(t, err)

	remote, ok := checkout.Match(urlScm{url: "https://github.com/olblak/updatecli.git"})
	assert.True(t, ok, "the fork, as origin")
	assert.Equal(t, "origin", remote)

	remote, ok = checkout.Match(urlScm{url: "git@github.com:updatecli/updatecli.git"})
	assert.True(t, ok, "the upstream repository of a fork, in another url form")
	assert.Equal(t, "mirror", remote, "the first name in alphabetical order, after origin")

	_, ok = checkout.Match(urlScm{url: "https://github.com/updatecli/website.git"})
	assert.False(t, ok, "another repository")

	_, ok = checkout.Match(urlScm{url: ""})
	assert.False(t, ok, "an scm without url")
}

func TestLocalCheckoutHandler(t *testing.T) {
	inner := urlScm{url: "https://github.com/updatecli/updatecli.git"}
	handler := (&LocalCheckout{Directory: "/repo"}).Wrap(inner)

	assert.True(t, IsLocalCheckout(handler))
	assert.False(t, IsLocalCheckout(inner))
	assert.Equal(t, inner, Unwrap(handler), "actions reach the scm kind they need")
	assert.Equal(t, inner, Unwrap(inner))

	assert.Equal(t, "/repo", handler.GetDirectory())
	assert.Equal(t, inner.GetURL(), handler.GetURL())
	source, working, target := handler.GetBranches()
	assert.Equal(t, []string{"main", "updatecli_main", "main"}, []string{source, working, target})
	assert.Contains(t, handler.Summary(), "local checkout /repo")

	directory, err := handler.Clone()
	require.NoError(t, err)
	assert.Equal(t, "/repo", directory)
	require.NoError(t, handler.Checkout())
	require.NoError(t, handler.Clean())

	files, err := handler.GetChangedFiles("/repo")
	require.NoError(t, err)
	assert.Empty(t, files, "every change in the local checkout belongs to its author")

	_, err = handler.IsRemoteWorkingBranchExist()
	assert.ErrorIs(t, err, ErrLocalCheckoutRemoteUnknown, "the remote state is unknown, not absent")

	cleaned, err := handler.CleanWorkingBranch()
	require.NoError(t, err)
	assert.False(t, cleaned)

	_, err = handler.IsRemoteBranchUpToDate()
	assert.ErrorIs(t, err, ErrLocalCheckoutReadOnly)
	assert.ErrorIs(t, handler.Add([]string{"file"}), ErrLocalCheckoutReadOnly)
	assert.ErrorIs(t, handler.Commit(context.Background(), "message"), ErrLocalCheckoutReadOnly)
	_, err = handler.Push()
	assert.ErrorIs(t, err, ErrLocalCheckoutReadOnly)
	assert.ErrorIs(t, handler.PushTag("v1"), ErrLocalCheckoutReadOnly)
	assert.ErrorIs(t, handler.PushBranch("branch"), ErrLocalCheckoutReadOnly)
}
