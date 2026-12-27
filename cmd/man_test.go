package cmd

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestManSinglePage(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "315532800")

	var out strings.Builder
	require.NoError(t, writeManPage(&out, rootCmd))
	page := out.String()
	require.Equal(t, 1, strings.Count(page, ".TH "))
	require.Contains(t, page, `.TH UPDATECLI 1 "1980-01-01"`)
	require.Contains(t, page, "updatecli manifest init <path>")
	require.Contains(t, page, "updatecli pipeline apply")
	require.Contains(t, page, "-c, --config")
	require.Contains(t, page, "updatecli udash login app.updatecli.io")
	require.Contains(t, page, "<url>/api/v1beta1")
	require.Equal(t, 1, strings.Count(page, "--debug"))
	require.NotContains(t, page, "updatecli docs")
	require.NotContains(t, page, "SEE ALSO")

	// At midnight UTC the local date is still the previous day in UTC-8.
	local := time.Local
	t.Cleanup(func() { time.Local = local })
	time.Local = time.FixedZone("UTC-8", -8*60*60)
	out.Reset()
	require.NoError(t, writeManPage(&out, rootCmd))
	require.Equal(t, page, out.String())
}

func TestManInvalidSourceDateEpoch(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "yesterday")
	require.ErrorContains(t, writeManPage(io.Discard, rootCmd), "SOURCE_DATE_EPOCH")
}
