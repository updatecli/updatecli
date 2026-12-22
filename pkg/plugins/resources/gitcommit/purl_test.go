package gitcommit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			spec: Spec{URL: "https://github.com/updatecli/updatecli.git"},
			want: "pkg:github/updatecli/updatecli",
		},
		{
			name: "ssh url",
			spec: Spec{URL: "git@github.com:updatecli/updatecli.git"},
			want: "pkg:github/updatecli/updatecli",
		},
		{
			name: "no url: the repository comes from the scm or a path",
			spec: Spec{Path: "/tmp/repository"},
			want: "",
		},
		{
			name:    "invalid url",
			spec:    Spec{URL: "updatecli"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&GitCommit{spec: tt.spec}).Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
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
			got, err := (&GitCommit{spec: tt.spec}).PurlFromSCM("git@github.com:updatecli/updatecli.git")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
