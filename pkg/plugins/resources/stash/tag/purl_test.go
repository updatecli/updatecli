package tag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/core/purl"
	"github.com/updatecli/updatecli/pkg/plugins/resources/stash/client"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name    string
		spec    Spec
		want    string
		wantErr bool
	}{
		{
			name: "self-hosted instance",
			spec: Spec{Spec: client.Spec{URL: "https://bitbucket.example.com"}, Owner: "PROJ", Repository: "app"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fbitbucket.example.com%2FPROJ%2Fapp",
		},
		{
			name: "url without scheme",
			spec: Spec{Spec: client.Spec{URL: "bitbucket.example.com"}, Owner: "PROJ", Repository: "app"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fbitbucket.example.com%2FPROJ%2Fapp",
		},
		{
			name:    "missing url",
			spec:    Spec{Owner: "PROJ", Repository: "app"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&Stash{spec: tt.spec}).Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPurlCloneURLMismatch documents a known limit: Bitbucket Server clone urls
// carry a "/scm/" prefix over https, which the stash/tag identity does not, so a
// gittag reading that clone url reports another purl. The project key case may
// differ as well. Manifests can align both with the "purl" setting.
func TestPurlCloneURLMismatch(t *testing.T) {
	stashPurl, err := (&Stash{spec: Spec{
		Spec:       client.Spec{URL: "https://bitbucket.example.com"},
		Owner:      "PROJ",
		Repository: "app",
	}}).Purl()
	require.NoError(t, err)

	clonePurl, err := purl.FromRepoURL("https://bitbucket.example.com/scm/proj/app.git")
	require.NoError(t, err)

	assert.NotEqual(t, stashPurl, clonePurl)
}
