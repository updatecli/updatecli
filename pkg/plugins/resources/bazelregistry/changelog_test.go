package bazelregistry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/result"
)

// forgeSearch records the arguments of a stubbed forge search.
type forgeSearch struct {
	repository, from, to string
}

// stubForge replaces the forge search for the test, recording its calls. Only
// the repository released has release notes.
func stubForge(t *testing.T, released string) *[]forgeSearch {
	t.Helper()

	var calls []forgeSearch
	previous := searchForge
	searchForge = func(repository, from, to string) *result.Changelogs {
		calls = append(calls, forgeSearch{repository: repository, from: from, to: to})
		if repository != released {
			return nil
		}
		return &result.Changelogs{{Title: to}}
	}
	t.Cleanup(func() { searchForge = previous })

	return &calls
}

func TestChangelog(t *testing.T) {
	const (
		released = "https://github.com/owner/repo"
		mirror   = "https://ftp.example.com/repo/"
	)
	notes := &result.Changelogs{{Title: "1.2.0"}}

	testdata := []struct {
		name          string
		repositories  []string
		from          string
		to            string
		expectedCalls []forgeSearch
		expected      *result.Changelogs
	}{
		{
			name:          "github shorthand",
			repositories:  []string{"github:owner/repo"},
			from:          "1.0.0",
			to:            "1.2.0",
			expectedCalls: []forgeSearch{{released, "1.0.0", "1.2.0"}},
			expected:      notes,
		},
		{
			name:          "first repository with release notes",
			repositories:  []string{mirror, released, "github:other/repo"},
			from:          "1.0.0",
			to:            "1.2.0",
			expectedCalls: []forgeSearch{{mirror, "1.0.0", "1.2.0"}, {released, "1.0.0", "1.2.0"}},
			expected:      notes,
		},
		{
			name:          "registry revisions of two releases",
			repositories:  []string{"github:owner/repo"},
			from:          "1.0.0.bcr.2",
			to:            "1.2.0-bcr.alpha.1",
			expectedCalls: []forgeSearch{{released, "1.0.0", "1.2.0"}},
			expected:      notes,
		},
		{
			name:         "new registry revision of the same release",
			repositories: []string{"github:owner/repo"},
			from:         "v1.2.0",
			to:           "1.2.0.bcr.1",
		},
		{
			name:          "unchanged registry revision",
			repositories:  []string{"github:owner/repo"},
			from:          "v1.2.0.bcr.1",
			to:            "1.2.0.bcr.1",
			expectedCalls: []forgeSearch{{released, "v1.2.0", "1.2.0"}},
			expected:      notes,
		},
		{
			name:          "more repositories than searched",
			repositories:  append(slices.Repeat([]string{mirror}, maxRepositories), "github:owner/repo"),
			from:          "1.0.0",
			to:            "1.2.0",
			expectedCalls: slices.Repeat([]forgeSearch{{mirror, "1.0.0", "1.2.0"}}, maxRepositories),
		},
		{
			name: "module missing from the registry",
			from: "1.0.0",
			to:   "1.2.0",
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubForge(t, released)

			b, err := New(Spec{Module: "repo", URL: "https://registry.example.com/modules/{module}/metadata.json"})
			require.NoError(t, err)
			b.webClient = &httpclient.MockClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					assert.Equal(t, "https://registry.example.com/modules/repo/metadata.json", req.URL.String())

					status := http.StatusOK
					if tt.repositories == nil {
						status = http.StatusNotFound
					}
					body, err := json.Marshal(Metadata{Versions: []string{"1.2.0"}, Repository: tt.repositories})
					require.NoError(t, err)
					return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body))}, nil
				},
			}

			assert.Equal(t, tt.expected, b.Changelog(tt.from, tt.to))
			assert.Equal(t, tt.expectedCalls, *calls)
		})
	}
}
