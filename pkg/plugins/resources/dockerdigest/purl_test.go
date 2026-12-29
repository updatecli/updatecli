package dockerdigest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The resource package imports this one, so the resource.Identifier interface is
// asserted through its method set.
var _ interface{ Purl() (string, error) } = (*DockerDigest)(nil)

func TestPurl(t *testing.T) {
	tests := []struct {
		name  string
		image string
		want  string
	}{
		{name: "official image", image: "nginx", want: "pkg:docker/library/nginx"},
		{name: "official image, long form", image: "index.docker.io/library/nginx", want: "pkg:docker/library/nginx"},
		{name: "other registry", image: "ghcr.io/updatecli/updatecli", want: "pkg:docker/updatecli/updatecli?repository_url=ghcr.io"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := New(Spec{Image: tt.image, Tag: "latest"})
			require.NoError(t, err)

			got, err := d.Purl()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
