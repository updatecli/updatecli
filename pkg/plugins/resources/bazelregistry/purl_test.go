package bazelregistry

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
		{name: "bazel central registry by default", spec: Spec{Module: "rules_go"}, want: "pkg:bazel/rules_go"},
		{name: "bazel central registry set explicitly", spec: Spec{Module: "rules_go", URL: DefaultRegistryURL}, want: "pkg:bazel/rules_go"},
		{
			name: "custom registry identified by its root url",
			spec: Spec{Module: "rules_go", URL: "https://mycompany.com/bazel-registry/modules/{module}/metadata.json"},
			want: "pkg:bazel/rules_go?repository_url=https:%2F%2Fmycompany.com%2Fbazel-registry",
		},
		{
			name: "custom registry with a query, which may select another feed",
			spec: Spec{Module: "rules_go", URL: "https://mycompany.com/bazel-registry/modules/{module}/metadata.json?ref=main"},
			want: "",
		},
		{
			name: "custom registry with an escaped path separator",
			spec: Spec{Module: "rules_go", URL: "https://mycompany.com/bazel%2Fregistry/modules/{module}/metadata.json"},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := New(tt.spec)
			require.NoError(t, err)

			got, err := b.Purl()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
