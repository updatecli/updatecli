package helm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The resource package imports this one, so the resource.Identifier interface is
// asserted through its method set.
var _ interface{ Purl() (string, error) } = (*Chart)(nil)

func TestPurl(t *testing.T) {
	tests := []struct {
		name    string
		spec    Spec
		want    string
		wantErr bool
	}{
		{
			name: "chart repository",
			spec: Spec{URL: "https://charts.jenkins.io", Name: "jenkins"},
			want: "pkg:helm/jenkins?repository_url=https:%2F%2Fcharts.jenkins.io",
		},
		{
			name: "chart repository in a directory named index.yaml",
			spec: Spec{URL: "https://example.com/index.yaml/", Name: "jenkins"},
			want: "pkg:helm/jenkins?repository_url=https:%2F%2Fexample.com%2Findex.yaml",
		},
		{
			name: "chart repository naming its index",
			spec: Spec{URL: "https://charts.jenkins.io/index.yaml", Name: "jenkins"},
			want: "pkg:helm/jenkins?repository_url=https:%2F%2Fcharts.jenkins.io",
		},
		{
			name: "chart repository, trailing slash",
			spec: Spec{URL: "https://charts.jenkins.io/", Name: "jenkins"},
			want: "pkg:helm/jenkins?repository_url=https:%2F%2Fcharts.jenkins.io",
		},
		{
			name: "oci registry",
			spec: Spec{URL: "oci://ghcr.io/olblak/charts/", Name: "upgrade-responder"},
			want: "pkg:oci/upgrade-responder?repository_url=ghcr.io%2Folblak%2Fcharts%2Fupgrade-responder",
		},
		{
			name: "chart repository, credentials left out",
			spec: Spec{URL: "https://bot:s3cr3t@charts.example.com/", Name: "mychart"},
			want: "pkg:helm/mychart?repository_url=https:%2F%2Fcharts.example.com",
		},
		{
			name: "chart repository with a query, which may select another feed",
			spec: Spec{URL: "https://charts.example.com/?feed=stable", Name: "mychart"},
			want: "",
		},
		{
			name: "chart repository with an escaped path separator",
			spec: Spec{URL: "https://charts.example.com/team%2Fstable", Name: "mychart"},
			want: "",
		},
		{
			name: "chart repository on its default port",
			spec: Spec{URL: "https://charts.example.com:443/stable", Name: "mychart"},
			want: "pkg:helm/mychart?repository_url=https:%2F%2Fcharts.example.com%2Fstable",
		},
		{
			name: "oci registry, credentials and query left out",
			spec: Spec{URL: "oci://bot:s3cr3t@ghcr.io/olblak/charts?token=abc", Name: "upgrade-responder"},
			want: "pkg:oci/upgrade-responder?repository_url=ghcr.io%2Folblak%2Fcharts%2Fupgrade-responder",
		},
		{
			name: "local chart repository",
			spec: Spec{URL: "file:///home/alice/charts", Name: "mychart"},
			want: "",
		},
		{
			name: "local chart repository without scheme",
			spec: Spec{URL: "/home/alice/private-charts", Name: "mychart"},
			want: "",
		},
		{
			name: "local index without scheme",
			spec: Spec{URL: "index.yaml", Name: "mychart"},
			want: "",
		},
		{
			name: "no repository url",
			spec: Spec{Name: "mychart"},
			want: "",
		},
		{
			name:    "missing chart name",
			spec:    Spec{URL: "https://charts.jenkins.io", File: "Chart.yaml", Key: "$.version"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The error case is built directly, to exercise the guard of Purl itself.
			c := &Chart{spec: tt.spec}
			if !tt.wantErr {
				var err error
				c, err = New(tt.spec)
				require.NoError(t, err)
			}

			got, err := c.Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
