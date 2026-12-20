package pullrequest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/scms/tangled"
)

func TestNewCredentialsFromEnv(t *testing.T) {
	g, err := tangled.New(map[string]any{"owner": "did:plc:owner", "repository": "project"}, "test")
	require.NoError(t, err)

	// Nothing set: the error names the environment variables.
	t.Setenv(EnvironmentUsername, "")
	t.Setenv(EnvironmentAppPassword, "")
	_, err = New(map[string]any{"pds": "https://pds.test"}, g)
	require.ErrorContains(t, err, "username (or UPDATECLI_TANGLED_USERNAME), password (or UPDATECLI_TANGLED_APP_PASSWORD)")

	// The environment fills what the manifest leaves empty.
	t.Setenv(EnvironmentUsername, "did:plc:env")
	t.Setenv(EnvironmentAppPassword, "env password")
	a, err := New(map[string]any{"pds": "https://pds.test"}, g)
	require.NoError(t, err)
	assert.Equal(t, "did:plc:env", a.spec.Username)
	assert.Equal(t, "env password", a.spec.Password)

	// A value from the manifest always wins.
	a, err = New(map[string]any{"pds": "https://pds.test", "username": "did:plc:spec", "password": "spec password"}, g)
	require.NoError(t, err)
	assert.Equal(t, "did:plc:spec", a.spec.Username)
	assert.Equal(t, "spec password", a.spec.Password)

	// The PDS has no default.
	_, err = New(map[string]any{}, g)
	require.ErrorContains(t, err, "requires pds")
}
