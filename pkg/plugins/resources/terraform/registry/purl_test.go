package registry

import (
	"testing"

	terraformRegistryAddress "github.com/hashicorp/terraform-registry-address"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newOfflineRegistry returns a resource for a registry address without the service
// discovery New runs against the registry.
func newOfflineRegistry(t *testing.T, registryType, rawString string) *TerraformRegistry {
	t.Helper()

	r := &TerraformRegistry{registryAddress: registryAddress{registryType: registryType}}

	switch registryType {
	case TypeProvider:
		provider, err := terraformRegistryAddress.ParseProviderSource(rawString)
		require.NoError(t, err)
		r.registryAddress.provider = provider
	case TypeModule:
		module, err := terraformRegistryAddress.ParseModuleSource(rawString)
		require.NoError(t, err)
		r.registryAddress.module = module
	}

	return r
}

func TestPurl(t *testing.T) {
	tests := []struct {
		name         string
		registryType string
		rawString    string
		want         string
		wantErr      bool
	}{
		{
			name:         "provider on the default registry",
			registryType: TypeProvider, rawString: "hashicorp/kubernetes",
			want: "pkg:terraform/hashicorp/kubernetes?type=provider",
		},
		{
			name:         "provider with the default hostname spelled out",
			registryType: TypeProvider, rawString: "registry.terraform.io/hashicorp/kubernetes",
			want: "pkg:terraform/hashicorp/kubernetes?type=provider",
		},
		{
			name:         "module identified by namespace, name and target system",
			registryType: TypeModule, rawString: "terraform-aws-modules/vpc/aws",
			want: "pkg:terraform/terraform-aws-modules/vpc/aws?type=module",
		},
		{
			name:         "module on another registry",
			registryType: TypeModule, rawString: "app.terraform.io/terraform-aws-modules/vpc/aws",
			want: "pkg:terraform/terraform-aws-modules/vpc/aws?repository_url=app.terraform.io&type=module",
		},
		{
			name:         "unknown type",
			registryType: "datasource",
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newOfflineRegistry(t, tt.registryType, tt.rawString).Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
