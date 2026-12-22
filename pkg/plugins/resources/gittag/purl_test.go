package gittag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/core/purl"
	giteaRelease "github.com/updatecli/updatecli/pkg/plugins/resources/gitea/release"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name    string
		spec    Spec
		want    string
		wantErr bool
	}{
		{
			name: "github repository",
			spec: Spec{URL: "https://github.com/golang/go.git"},
			want: "pkg:github/golang/go",
		},
		{
			name: "self-hosted repository over ssh",
			spec: Spec{URL: "ssh://git@git.example.com:2222/team/app.git"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fgit.example.com%2Fteam%2Fapp",
		},
		{
			name: "no url: the repository comes from the scm or a path",
			spec: Spec{Path: "/tmp/repository"},
			want: "",
		},
		{
			name: "path wins over url",
			spec: Spec{URL: "https://github.com/updatecli/updatecli.git", Path: "./vendor/other-repo"},
			want: "",
		},
		{
			name:    "invalid url",
			spec:    Spec{URL: "golang"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&GitTag{spec: tt.spec}).Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPurlConvergence checks that a git tag and a release of the same repository
// report the same identity, whatever resource reads it.
func TestPurlConvergence(t *testing.T) {
	t.Run("github", func(t *testing.T) {
		tagPurl, err := (&GitTag{spec: Spec{URL: "https://github.com/golang/go.git"}}).Purl()
		require.NoError(t, err)

		// What the githubrelease resource uses for golang/go on github.com.
		releasePurl, err := purl.FromRepo("", "github.com", "golang", "go")
		require.NoError(t, err)

		assert.Equal(t, releasePurl, tagPurl)
	})

	t.Run("self-hosted gitea", func(t *testing.T) {
		tagPurl, err := (&GitTag{spec: Spec{URL: "git@gitea.example.com:team/app.git"}}).Purl()
		require.NoError(t, err)

		// Specs are decoded from the manifest, as a map.
		release, err := giteaRelease.New(map[string]any{
			"url":        "gitea.example.com",
			"owner":      "team",
			"repository": "app",
		})
		require.NoError(t, err)

		releasePurl, err := release.Purl()
		require.NoError(t, err)

		assert.Equal(t, releasePurl, tagPurl)
	})
}

func TestPurlFromSCM(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
		want string
	}{
		{name: "the scm repository", spec: Spec{}, want: "pkg:github/updatecli/updatecli"},
		{name: "the spec url wins", spec: Spec{URL: "https://github.com/golang/go.git"}, want: "pkg:github/golang/go"},
		{name: "a local path identifies no package", spec: Spec{Path: "/tmp/repository"}, want: ""},
		{name: "a blank path is a local path too, as the plugin reads it", spec: Spec{Path: " "}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&GitTag{spec: tt.spec}).PurlFromSCM("git@github.com:updatecli/updatecli.git")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
