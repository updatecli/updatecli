package npm

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurl(t *testing.T) {
	// New reads the user npmrc, which must not change the expected purls.
	t.Setenv("HOME", t.TempDir())

	tests := []struct {
		name string
		spec Spec
		want string
	}{
		{name: "package", spec: Spec{Name: "axios"}, want: "pkg:npm/axios"},
		{name: "scoped package", spec: Spec{Name: "@updatecli/website"}, want: "pkg:npm/%40updatecli/website"},
		{name: "default registry spelled differently", spec: Spec{Name: "axios", URL: "http://Registry.npmjs.org"}, want: "pkg:npm/axios"},
		{
			name: "custom registry without credentials or trailing slash",
			spec: Spec{Name: "axios", URL: "https://user:secret@npm.example.com/repository/npm/"},
			want: "pkg:npm/axios?repository_url=https:%2F%2Fnpm.example.com%2Frepository%2Fnpm",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, err := New(tt.spec)
			require.NoError(t, err)

			got, err := n.Purl()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPurlScopedRegistry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	n, err := New(Spec{Name: "@company/lib"})
	require.NoError(t, err)

	n.rcConfig.Registries["company"] = Registry{Url: "https://npm.company.com/"}
	n.rcConfig.Scopes["@company"] = "company"

	got, err := n.Purl()
	require.NoError(t, err)
	assert.Equal(t, "pkg:npm/%40company/lib?repository_url=https:%2F%2Fnpm.company.com", got)
}

func TestPurlScopedRegistryPathLeftOut(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".npmrc"),
		[]byte("@acme:registry=https://npm.fury.io/s3cr3t/\n//npm.fury.io/s3cr3t/:_authToken=x\n"), 0o600))

	n, err := New(Spec{Name: "@acme/lib"})
	require.NoError(t, err)

	got, err := n.Purl()
	require.NoError(t, err)
	assert.Empty(t, got, "a npmrc registry path, missing from the report configuration, must not be published")

	// The same registry set by "url", which reports carry anyway, keeps its identity.
	n, err = New(Spec{Name: "lib", URL: "https://npm.fury.io/acme/"})
	require.NoError(t, err)
	got, err = n.Purl()
	require.NoError(t, err)
	assert.Equal(t, "pkg:npm/lib?repository_url=https:%2F%2Fnpm.fury.io%2Facme", got)
}

func TestPurlScopedRegistryWithoutToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".npmrc"), []byte("@acme:registry=https://npm.acme.io/\n"), 0o600))

	n, err := New(Spec{Name: "@acme/lib"})
	require.NoError(t, err)

	got, err := n.Purl()
	require.NoError(t, err)
	assert.Equal(t, "pkg:npm/%40acme/lib?repository_url=https:%2F%2Fnpm.acme.io", got)
}

func TestPurlScopedRegistryOverHTTP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".npmrc"), []byte("@corp:registry=http://npm.corp.local/\n"), 0o600))

	n, err := New(Spec{Name: "@corp/lib"})
	require.NoError(t, err)

	got, err := n.Purl()
	require.NoError(t, err)
	assert.Empty(t, got, "a scope registry Updatecli does not read must not give the public identity")

	// Other packages keep their identity.
	n, err = New(Spec{Name: "axios"})
	require.NoError(t, err)
	got, err = n.Purl()
	require.NoError(t, err)
	assert.Equal(t, "pkg:npm/axios", got)
}
