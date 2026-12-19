package refs

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestSources(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))
		q := r.URL.Query()
		if r.URL.Path == "/xrpc/org.tangled.repo.getRepoByName" {
			assert.Equal(t, "did:plc:owner", q.Get("owner"))
			assert.Equal(t, "project", q.Get("name"))
			fmt.Fprint(w, `{"uri":"at://did:plc:project/org.tangled.repo.manifest/self"}`)
			return
		}
		assert.Equal(t, "did:plc:project", q.Get("repo"))
		switch r.URL.Path {
		case "/xrpc/org.tangled.temp.git.listBranches":
			fmt.Fprint(w, `{"branches":[{"name":"main"},{"name":"old"}]}`)
		case "/xrpc/org.tangled.temp.git.listTags":
			if q.Get("cursor") == "" {
				fmt.Fprint(w, `{"cursor":"next","tags":[{"name":"v2.0.0"}]}`)
			} else {
				assert.Equal(t, "next", q.Get("cursor"))
				fmt.Fprint(w, `{"tags":[{"name":"v1.2.3"},{"name":"v1.0.0"},{"name":"Jan-02-2006"}]}`)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	spec := map[string]any{"owner": "did:plc:owner", "repository": "project", "apiurl": srv.URL}
	branch, err := New(Branch, spec)
	require.NoError(t, err)
	branch.client.HTTP.Transport = srv.Client().Transport
	var out result.Source
	require.NoError(t, branch.Source(t.Context(), pathresolver.Resolver{}, &out))
	require.Equal(t, "main", out.Information)
	require.Equal(t, result.SUCCESS, out.Result)
	spec["versionfilter"] = map[string]any{"kind": "semver", "pattern": "1.x"}
	tag, err := New(Tag, spec)
	require.NoError(t, err)
	tag.client.HTTP.Transport = srv.Client().Transport
	require.NoError(t, tag.Source(t.Context(), pathresolver.Resolver{}, &out))
	require.Equal(t, "v1.2.3", out.Information)
	ok, _, err := tag.Condition(t.Context(), "v1.0.0", nil, pathresolver.Resolver{})
	require.NoError(t, err)
	require.True(t, ok)
	spec["tag"] = "v1.0.0"
	tagCondition, err := New(Tag, spec)
	require.NoError(t, err)
	tagCondition.client.HTTP.Transport = srv.Client().Transport
	ok, message, err := tagCondition.Condition(t.Context(), "absent", nil, pathresolver.Resolver{})
	require.NoError(t, err)
	require.True(t, ok, message)
	spec["tag"] = "absent"
	missingTag, err := New(Tag, spec)
	require.NoError(t, err)
	missingTag.client.HTTP.Transport = srv.Client().Transport
	ok, message, err = missingTag.Condition(t.Context(), "v1.0.0", nil, pathresolver.Resolver{})
	require.NoError(t, err)
	require.False(t, ok, message)
	assert.Contains(t, message, `"absent"`)
	spec["branch"] = "old"
	branchCondition, err := New(Branch, spec)
	require.NoError(t, err)
	branchCondition.client.HTTP.Transport = srv.Client().Transport
	ok, message, err = branchCondition.Condition(t.Context(), "absent", nil, pathresolver.Resolver{})
	require.NoError(t, err)
	require.True(t, ok, message)
	spec["versionfilter"] = map[string]any{"kind": "time", "pattern": "Jan-2-2006"}
	dateTag, err := New(Tag, spec)
	require.NoError(t, err)
	dateTag.client.HTTP.Transport = srv.Client().Transport
	var dateOut result.Source
	require.Error(t, dateTag.Source(t.Context(), pathresolver.Resolver{}, &dateOut))
	require.NotEqual(t, result.SUCCESS, dateOut.Result)
	spec["versionfilter"] = map[string]any{"pattern": "absent"}
	missing, err := New(Branch, spec)
	require.NoError(t, err)
	missing.client.HTTP.Transport = srv.Client().Transport
	require.Error(t, missing.Source(t.Context(), pathresolver.Resolver{}, &out))
}
