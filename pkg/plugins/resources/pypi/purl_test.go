package pypi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
		want string
	}{
		{name: "package", spec: Spec{Name: "requests"}, want: "pkg:pypi/requests"},
		{name: "name is normalized", spec: Spec{Name: "Django_Rest"}, want: "pkg:pypi/django-rest"},
		{name: "default index spelled differently", spec: Spec{Name: "requests", URL: "http://PyPI.org"}, want: "pkg:pypi/requests"},
		{
			name: "custom index",
			spec: Spec{Name: "requests", URL: "https://test.pypi.org/"},
			want: "pkg:pypi/requests?repository_url=https:%2F%2Ftest.pypi.org",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := New(tt.spec)
			require.NoError(t, err)

			got, err := p.Purl()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
