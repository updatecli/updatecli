package release

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/plugins/resources/gitea/client"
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
			spec: Spec{Spec: client.Spec{URL: "https://gitea.example.com/"}, Owner: "team", Repository: "app"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fgitea.example.com%2Fteam%2Fapp",
		},
		{
			name: "url without scheme",
			spec: Spec{Spec: client.Spec{URL: "gitea.example.com"}, Owner: "team", Repository: "app"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fgitea.example.com%2Fteam%2Fapp",
		},
		{
			name:    "missing url",
			spec:    Spec{Owner: "team", Repository: "app"},
			wantErr: true,
		},
		{
			name:    "missing repository",
			spec:    Spec{Spec: client.Spec{URL: "https://gitea.example.com"}, Owner: "team"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&Gitea{spec: tt.spec}).Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
