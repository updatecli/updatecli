package docker

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		image   string
		want    string
		wantErr bool
	}{
		// Every spelling of a Docker Hub official image gives the same purl.
		{image: "nginx", want: "pkg:docker/library/nginx"},
		{image: "library/nginx", want: "pkg:docker/library/nginx"},
		{image: "docker.io/nginx", want: "pkg:docker/library/nginx"},
		{image: "docker.io/library/nginx", want: "pkg:docker/library/nginx"},
		{image: "index.docker.io/library/nginx", want: "pkg:docker/library/nginx"},
		{image: "registry-1.docker.io/library/nginx", want: "pkg:docker/library/nginx"},
		// Tag and digest are not part of the identity.
		{image: "nginx:1.27", want: "pkg:docker/library/nginx"},
		{image: "nginx@sha256:0000000000000000000000000000000000000000000000000000000000000000", want: "pkg:docker/library/nginx"},
		{image: "updatecli/updatecli:v0.100.0", want: "pkg:docker/updatecli/updatecli"},
		// Other registries.
		{image: "ghcr.io/updatecli/updatecli", want: "pkg:docker/updatecli/updatecli?repository_url=ghcr.io"},
		{image: "ghcr.io/updatecli/updatecli:latest", want: "pkg:docker/updatecli/updatecli?repository_url=ghcr.io"},
		// Registry hosts are case insensitive.
		{image: "Docker.io/library/nginx", want: "pkg:docker/library/nginx"},
		{image: "GHCR.io/updatecli/updatecli", want: "pkg:docker/updatecli/updatecli?repository_url=ghcr.io"},
		{image: "Registry.Example.com:5000/team/app", want: "pkg:docker/team/app?repository_url=registry.example.com:5000"},
		{image: "localhost:5000/team/app/api:1.0", want: ""},
		{image: "127.0.0.1:5000/team/app", want: ""},
		{image: "registry.example.com:5000/team/app/api:1.0", want: "pkg:docker/team/app/api?repository_url=registry.example.com:5000"},
		{image: "quay.io/app", want: "pkg:docker/app?repository_url=quay.io"},
		{image: "", wantErr: true},
		{image: "Not A Valid Image", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.image, func(t *testing.T) {
			got, err := Purl(tt.image)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPurlErrorHidesImage(t *testing.T) {
	_, err := Purl("user:secret@registry.example.com/app")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
}

func TestPurlLocalhost4(t *testing.T) {
	got, err := Purl("localhost4:5000/app")
	require.NoError(t, err)
	assert.Empty(t, got)
}
