package bazelmod

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v69/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	githubChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/github/v3"
	"github.com/updatecli/updatecli/pkg/plugins/resources/bazelregistry"
)

func TestChangelog(t *testing.T) {
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.Path)
		_, _ = w.Write([]byte(`{"versions": ["0.52.0"], "repository": ["github:test/test"]}`))
	}))
	t.Cleanup(server.Close)

	previousRegistry := newRegistry
	t.Cleanup(func() { newRegistry = previousRegistry })
	newRegistry = func(spec any) (*bazelregistry.Bazelregistry, error) {
		// Without url, the module is looked up in the Bazel Central Registry.
		assert.Equal(t, bazelregistry.Spec{Module: "rules_go"}, spec)
		return bazelregistry.New(bazelregistry.Spec{Module: "rules_go", URL: server.URL + "/{module}/metadata.json"})
	}

	previousCatalog := githubChangelog.Catalog
	t.Cleanup(func() { githubChangelog.Catalog = previousCatalog })
	key := base64.StdEncoding.EncodeToString([]byte("|test|test|0.50.0|0.52.0"))
	githubChangelog.Catalog = map[string][]*github.RepositoryRelease{
		key: {
			{TagName: github.Ptr("v0.52.0"), Body: github.Ptr("Release notes")},
			{TagName: github.Ptr("v0.50.0")},
		},
	}

	b, err := New(Spec{File: "MODULE.bazel", Module: "rules_go"})
	require.NoError(t, err)

	assert.Nil(t, b.Changelog("0.50.0", ""))
	assert.Empty(t, requested)

	notes := b.Changelog("0.50.0", "0.52.0")
	require.NotNil(t, notes)
	require.Len(t, *notes, 1)
	assert.Equal(t, "Release notes", (*notes)[0].Body)
	assert.Equal(t, []string{"/rules_go/metadata.json"}, requested)
}
