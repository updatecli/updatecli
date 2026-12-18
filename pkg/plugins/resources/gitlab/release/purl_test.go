package release

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/client"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name    string
		spec    Spec
		want    string
		wantErr bool
	}{
		{
			name: "gitlab.com by default",
			spec: Spec{Owner: "gitlab-org", Repository: "gitlab"},
			want: "pkg:gitlab/gitlab-org/gitlab",
		},
		{
			name: "subgroup owner",
			spec: Spec{Owner: "group/subgroup", Repository: "project"},
			want: "pkg:gitlab/group/subgroup/project",
		},
		{
			name: "explicit gitlab.com with trailing slash",
			spec: Spec{Spec: client.Spec{URL: "https://gitlab.com/"}, Owner: "gitlab-org", Repository: "gitlab"},
			want: "pkg:gitlab/gitlab-org/gitlab",
		},
		{
			name: "self-hosted instance under a sub-path, api url",
			spec: Spec{Spec: client.Spec{URL: "https://example.com/gitlab/api/v4/"}, Owner: "team", Repository: "app"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fexample.com%2Fgitlab%2Fteam%2Fapp",
		},
		{
			name: "self-hosted instance without scheme",
			spec: Spec{Spec: client.Spec{URL: "gitlab.example.com"}, Owner: "team", Repository: "app"},
			want: "pkg:generic/app?vcs_url=git%2Bhttps:%2F%2Fgitlab.example.com%2Fteam%2Fapp",
		},
		{
			name:    "missing owner",
			spec:    Spec{Repository: "app"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&Gitlab{spec: tt.spec}).Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
