package gitgeneric

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoteURLsSkipsRemoteWithoutURL(t *testing.T) {
	directory := t.TempDir()
	_, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	config, err := os.OpenFile(filepath.Join(directory, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = config.WriteString("[remote \"origin\"]\n\turl = https://github.com/updatecli/updatecli.git\n[remote \"nourl\"]\n\tfetch = +refs/heads/*:refs/remotes/nourl/*\n")
	require.NoError(t, err)
	require.NoError(t, config.Close())

	remotes, err := GoGit{}.RemoteURLs(directory)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"origin": "https://github.com/updatecli/updatecli.git"}, remotes)
}

func TestRemoteURLsInLinkedWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}

	base := t.TempDir()
	main := filepath.Join(base, "main")
	require.NoError(t, os.Mkdir(main, 0o755))
	run(main, "init", "-q")
	run(main, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "--allow-empty", "-m", "init")
	run(main, "remote", "add", "origin", "https://github.com/updatecli/updatecli.git")

	linked := filepath.Join(base, "linked")
	run(main, "worktree", "add", "-q", linked)

	remotes, err := GoGit{}.RemoteURLs(linked)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"origin": "https://github.com/updatecli/updatecli.git"}, remotes)
}
