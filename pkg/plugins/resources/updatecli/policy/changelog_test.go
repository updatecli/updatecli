package policy

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/registry"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/oci"
)

func TestChangelog(t *testing.T) {
	changelogURL := newChangelogServer(t)
	reg := newTestRegistry(t, "", "")

	policyDigest := reg.push(t, "policy", "0.5.0", registry.PolicyArtifactType, false, map[string]string{registry.PolicyChangelogAnnotation: changelogURL})
	// The tag 0.5.0 moved to a manifest without changelog after a target pinned the first one.
	movedDigest := reg.push(t, "moved", "0.5.0", registry.PolicyArtifactType, false, map[string]string{registry.PolicyChangelogAnnotation: changelogURL})
	reg.push(t, "moved", "0.5.0", registry.PolicyArtifactType, false, map[string]string{registry.PolicyChangelogAnnotation: "https://example.com/CHANGELOG"})
	reg.push(t, "legacy", "0.5.0", registry.PolicyArtifactType, false, map[string]string{registry.LegacyPolicyChangelogAnnotation: changelogURL})
	reg.push(t, "both", "0.5.0", registry.PolicyArtifactType, false, map[string]string{
		registry.PolicyChangelogAnnotation:       changelogURL,
		registry.LegacyPolicyChangelogAnnotation: "https://example.com/wrong.md",
	})
	reg.push(t, "empty", "0.5.0", registry.PolicyArtifactType, false, map[string]string{registry.LegacyPolicyChangelogAnnotation: ""})
	reg.push(t, "notmarkdown", "0.5.0", registry.PolicyArtifactType, false, map[string]string{registry.PolicyChangelogAnnotation: "https://example.com/CHANGELOG"})
	reg.push(t, "image", "0.5.0", "application/vnd.oci.image.config.v1+json", true, map[string]string{registry.PolicyChangelogAnnotation: changelogURL})

	digest := "@sha256:0000000000000000000000000000000000000000000000000000000000000000"

	all := &result.Changelogs{
		{Title: "0.5.0", Body: "- Add merge strategy", URL: changelogURL},
		{Title: "0.4.0", Body: "- Add labels", URL: changelogURL},
	}
	only := &result.Changelogs{
		{Title: "0.5.0", Body: "- Add merge strategy", URL: changelogURL},
	}

	testdata := []struct {
		name     string
		policy   string
		from     string
		to       string
		expected *result.Changelogs
	}{
		{
			name:     "every version since the one in the compose file, as the crawler writes them",
			policy:   "policy",
			from:     reg.host + "/policy:0.3.3" + digest,
			to:       "0.5.0@" + policyDigest,
			expected: all,
		},
		{
			name:     "the manifest the target pinned, after its tag moved",
			policy:   "moved",
			from:     "0.4.0",
			to:       "0.5.0@" + movedDigest,
			expected: only,
		},
		{name: "the tag moved, without digest", policy: "moved", from: "0.4.0", to: "0.5.0"},
		{name: "digest the registry doesn't hold", policy: "policy", to: "0.5.0" + digest},
		{
			name:     "only the new version when the target holds no version",
			policy:   "policy",
			from:     "unknown",
			to:       "0.5.0",
			expected: only,
		},
		{
			name:     "policy published before the Updatecli namespace",
			policy:   "legacy",
			from:     "0.3.3",
			to:       "0.5.0",
			expected: all,
		},
		{
			name:     "Updatecli namespace first",
			policy:   "both",
			from:     "0.4.0",
			to:       "0.5.0",
			expected: only,
		},
		{name: "empty annotation", policy: "empty", to: "0.5.0"},
		{name: "changelog not a markdown file", policy: "notmarkdown", to: "0.5.0"},
		{name: "not a policy", policy: "image", to: "0.5.0"},
		{name: "missing version", policy: "policy", to: "9.9.9"},
		{name: "no version", policy: "policy", to: digest},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			// A new resource, as the pipeline creates to retrieve the changelog
			p, err := New(Spec{Spec: oci.Spec{Name: reg.host + "/" + tt.policy}})
			require.NoError(t, err)

			assert.Equal(t, tt.expected, p.Changelog(tt.from, tt.to))
		})
	}
}

func TestChangelogWithCredentials(t *testing.T) {
	changelogURL := newChangelogServer(t)
	reg := newTestRegistry(t, "user", "secret")
	reg.push(t, "policy", "0.5.0", registry.PolicyArtifactType, false, map[string]string{registry.PolicyChangelogAnnotation: changelogURL})

	anonymous, err := New(Spec{Spec: oci.Spec{Name: reg.host + "/policy"}})
	require.NoError(t, err)
	assert.Nil(t, anonymous.Changelog("", "0.5.0"))

	spec := Spec{Spec: oci.Spec{Name: reg.host + "/policy"}}
	spec.Username = "user"
	spec.Password = "secret"
	authenticated, err := New(spec)
	require.NoError(t, err)

	assert.Equal(t, &result.Changelogs{
		{Title: "0.5.0", Body: "- Add merge strategy", URL: changelogURL},
	}, authenticated.Changelog("", "0.5.0"))
}

func TestSelectVersions(t *testing.T) {
	titles := []string{"Unreleased", "v0.6.0", "0.5.0", "0.4.0", "0.3.3"}

	testdata := []struct {
		name     string
		from     string
		to       string
		expected []string
	}{
		{name: "range", from: "0.3.3", to: "0.5.0", expected: []string{"0.5.0", "0.4.0"}},
		{name: "prefixed versions", from: "0.4.0", to: "v0.6.0", expected: []string{"v0.6.0", "0.5.0"}},
		{name: "prefix mismatch", from: "", to: "0.6.0", expected: []string{"v0.6.0"}},
		{name: "downgrade", from: "0.5.0", to: "0.4.0", expected: []string{"0.4.0"}},
		{name: "not a version", from: "", to: "Unreleased", expected: []string{"Unreleased"}},
		{name: "not found", from: "1.0.0", to: "2.0.0", expected: []string{}},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, selectVersions(titles, tt.from, tt.to))
		})
	}
}

func TestFetchChangelogTooLarge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", int(maxChangelogSize)+1)))
	}))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL + "/CHANGELOG.md")
	require.NoError(t, err)

	_, err = fetchChangelog(u)
	assert.Error(t, err)
}

func TestFetchChangelogTimeout(t *testing.T) {
	changelogTimeout = 100 * time.Millisecond
	t.Cleanup(func() { changelogTimeout = 30 * time.Second })

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stalled-headers.md" {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		// Headers and part of the body, then the body stalls.
		_, _ = w.Write([]byte("## 0.5.0\n"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	for _, path := range []string{"/stalled-headers.md", "/stalled-body.md"} {
		u, err := url.Parse(server.URL + path)
		require.NoError(t, err)

		start := time.Now()
		_, err = fetchChangelog(u)
		assert.Error(t, err, path)
		assert.Less(t, time.Since(start), 10*time.Second, path)
	}
}
