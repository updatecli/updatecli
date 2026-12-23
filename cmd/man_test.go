package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestManSinglePage(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "315532800")

	var out bytes.Buffer
	manCmd.SetOut(&out)
	t.Cleanup(func() { manCmd.SetOut(nil) })

	require.NoError(t, manCmd.RunE(manCmd, nil))
	page := out.String()
	require.Equal(t, 1, strings.Count(page, ".TH "))
	require.Contains(t, page, `.TH UPDATECLI 1 "1980-01-01"`)
	require.Contains(t, page, "updatecli manifest init <path>")
	require.Contains(t, page, "updatecli pipeline apply")
	require.Contains(t, page, "-c, --config")
	require.Contains(t, page, "updatecli udash login app.updatecli.io")
	require.Equal(t, 1, strings.Count(page, "--debug"))
	require.NotContains(t, page, "updatecli docs")
	require.NotContains(t, page, "SEE ALSO")

	out.Reset()
	require.NoError(t, manCmd.RunE(manCmd, nil))
	require.Equal(t, page, out.String())
}

func TestManInvalidSourceDateEpoch(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "yesterday")
	require.ErrorContains(t, manCmd.RunE(manCmd, nil), "SOURCE_DATE_EPOCH")
}
