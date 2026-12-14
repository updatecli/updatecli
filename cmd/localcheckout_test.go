package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddLocalCheckoutFlag(t *testing.T) {
	cmd := &cobra.Command{Use: "test"}
	addLocalCheckoutFlag(cmd)

	flag := cmd.Flags().Lookup("local-checkout")
	require.NotNil(t, flag)
	assert.Equal(t, "false", flag.DefValue)
	assert.NotContains(t, flag.Usage, "Experimental")

	for _, c := range []*cobra.Command{diffCmd, composeDiffCmd, pipelineDiffCmd} {
		assert.NotNil(t, c.Flags().Lookup("local-checkout"), c.CommandPath())
	}
	for _, c := range []*cobra.Command{applyCmd, composeApplyCmd, pipelineApplyCmd} {
		assert.Nil(t, c.Flags().Lookup("local-checkout"), "%s: the local checkout is read only", c.CommandPath())
	}
}

func TestApplyLocalCheckoutFlag(t *testing.T) {
	previousFlag := localCheckout
	previousCheckout, previousUdash := e.Options.Pipeline.LocalCheckout, e.Options.DisableUdashReport
	t.Cleanup(func() {
		localCheckout = previousFlag
		e.Options.Pipeline.LocalCheckout, e.Options.DisableUdashReport = previousCheckout, previousUdash
	})

	// The home directory stops the repository lookup, so no repository above the temporary
	// directories is ever found.
	base := t.TempDir()
	t.Setenv("HOME", base)

	e.Options.Pipeline.LocalCheckout = nil
	e.Options.DisableUdashReport = false

	localCheckout = false
	require.NoError(t, applyLocalCheckoutFlag())
	assert.Nil(t, e.Options.Pipeline.LocalCheckout, "without the flag, scms are cloned")

	localCheckout = true

	notARepository := filepath.Join(base, "plain")
	require.NoError(t, os.Mkdir(notARepository, 0o750))
	t.Chdir(notARepository)
	assert.ErrorContains(t, applyLocalCheckoutFlag(), "is not inside a git repository")

	repository := filepath.Join(base, "repository")
	r, err := git.PlainInit(repository, false)
	require.NoError(t, err)
	subDir := filepath.Join(repository, "updatecli.d")
	require.NoError(t, os.Mkdir(subDir, 0o750))
	t.Chdir(subDir)
	assert.ErrorContains(t, applyLocalCheckoutFlag(), "has no remote")

	_, err = r.CreateRemote(&gitconfig.RemoteConfig{Name: "origin", URLs: []string{"https://github.com/updatecli/updatecli.git"}})
	require.NoError(t, err)

	require.NoError(t, applyLocalCheckoutFlag())
	require.NotNil(t, e.Options.Pipeline.LocalCheckout)
	assert.Equal(t, repository, e.Options.Pipeline.LocalCheckout.Directory, "the root of the repository is used from any subfolder")
	assert.True(t, e.Options.DisableUdashReport, "no report is published to Udash")
}
