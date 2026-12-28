package dockerimage

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The resource package imports this one, so the resource.Identifier interface is
// asserted through its method set.
var _ interface{ Purl() (string, error) } = (*DockerImage)(nil)

func TestPurl(t *testing.T) {
	tests := []struct {
		name  string
		image string
		want  string
	}{
		{name: "official image", image: "nginx", want: "pkg:docker/library/nginx"},
		{name: "official image, long form", image: "docker.io/library/nginx", want: "pkg:docker/library/nginx"},
		{name: "tag is ignored", image: "updatecli/updatecli:latest", want: "pkg:docker/updatecli/updatecli"},
		{name: "other registry", image: "ghcr.io/updatecli/updatecli", want: "pkg:docker/updatecli/updatecli?repository_url=ghcr.io"},
		{name: "registry with a port", image: "registry.example.com:5000/team/app", want: "pkg:docker/team/app?repository_url=registry.example.com:5000"},
		{name: "local registry", image: "localhost:5000/team/app", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			di, err := New(Spec{Image: tt.image})
			require.NoError(t, err)

			got, err := di.Purl()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
