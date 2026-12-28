package cargopackage

import (
	"encoding/base64"
	"testing"

	"github.com/google/go-github/v69/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	githubChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/github/v3"
)

func TestChangelog(t *testing.T) {
	previous := githubChangelog.Catalog
	t.Cleanup(func() { githubChangelog.Catalog = previous })
	key := base64.StdEncoding.EncodeToString([]byte("|test|test|0.1.0|0.2.0"))
	githubChangelog.Catalog = map[string][]*github.RepositoryRelease{
		key: {
			{TagName: github.Ptr("v0.2.0"), Body: github.Ptr("Release notes"), HTMLURL: github.Ptr("https://github.com/test/test/releases/tag/v0.2.0")},
			{TagName: github.Ptr("v0.1.0")},
		},
	}

	cp, err := New(Spec{Package: "crate-test"}, false)
	require.NoError(t, err)
	cp.webClient = GetMockClient(cratesDefaultIndexApiUrl, "", existingPackageData, existingPackageStatus, "%s")

	notes := cp.Changelog("0.1.0", "0.2.0")
	require.NotNil(t, notes)
	require.Len(t, *notes, 1)
	assert.Equal(t, "Release notes", (*notes)[0].Body)

	cp.registry.URL = "https://registry.example.org/crates"
	cp.webClient = GetMockClient(cp.registry.URL, "", existingPackageData, existingPackageStatus, "%s")
	assert.Nil(t, cp.Changelog("0.1.0", "0.2.0"))
}
