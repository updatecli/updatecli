package githubrelease

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name    string
		spec    Spec
		want    string
		wantErr bool
	}{
		{
			name: "github.com by default",
			spec: Spec{Owner: "updatecli", Repository: "updatecli"},
			want: "pkg:github/updatecli/updatecli",
		},
		{
			name: "owner and repository are case insensitive",
			spec: Spec{Owner: "Updatecli", Repository: "Updatecli"},
			want: "pkg:github/updatecli/updatecli",
		},
		{
			name: "explicit github.com without scheme",
			spec: Spec{Owner: "golang", Repository: "go", URL: "github.com"},
			want: "pkg:github/golang/go",
		},
		{
			name: "api.github.com means github.com",
			spec: Spec{Owner: "golang", Repository: "go", URL: "https://api.github.com"},
			want: "pkg:github/golang/go",
		},
		{
			name: "GitHub Enterprise web url",
			spec: Spec{Owner: "team", Repository: "app", URL: "ghe.example.com"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fghe.example.com%2Fteam%2Fapp",
		},
		{
			name: "GitHub Enterprise api url gives the same identity",
			spec: Spec{Owner: "team", Repository: "app", URL: "https://ghe.example.com/api/v3/"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fghe.example.com%2Fteam%2Fapp",
		},
		{
			name:    "missing repository",
			spec:    Spec{Owner: "golang"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&GitHubRelease{spec: tt.spec}).Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPurlHiddenCredentials checks that a token holding a "/" in the url setting, whose
// start url.Parse reads as the host, never reaches the purl or the error.
func TestPurlHiddenCredentials(t *testing.T) {
	g := &GitHubRelease{spec: Spec{URL: "https://tok/en123@github.example.com", Owner: "org", Repository: "repo"}}

	got, err := g.Purl()
	require.Error(t, err)
	assert.Empty(t, got)
	assert.NotContains(t, err.Error(), "en123")
	assert.NotContains(t, err.Error(), "tok")
}

func TestPurlCredentialsEndingAuthorityEarly(t *testing.T) {
	for _, setting := range []string{"ghp_ab?cd@ghe.example.com", "https://ghp_ab#cd@ghe.example.com"} {
		t.Run(setting, func(t *testing.T) {
			g := &GitHubRelease{spec: Spec{URL: setting, Owner: "org", Repository: "repo"}}
			got, err := g.Purl()
			require.Error(t, err)
			assert.Empty(t, got)
			assert.NotContains(t, err.Error(), "ghp_ab")
		})
	}
}

// TestPurlKeepsScheme checks that a GitHub Enterprise instance served over http on
// port 443 gives the identity of a git remote of the same instance.
func TestPurlKeepsScheme(t *testing.T) {
	got, err := (&GitHubRelease{spec: Spec{Owner: "org", Repository: "repo", URL: "http://ghe.example.com:443"}}).Purl()
	require.NoError(t, err)
	want, err := purl.FromRepoURL("http://ghe.example.com:443/org/repo.git")
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, "pkg:generic/repo?vcs_url=git%2Bhttp:%2F%2Fghe.example.com:443%2Forg%2Frepo", got)
}
