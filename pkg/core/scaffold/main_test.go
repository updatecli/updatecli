package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/config"
	"go.yaml.in/yaml/v4"
)

func TestRun(t *testing.T) {

	testRootDir := filepath.Join(os.TempDir(), "updatecli", "test", "core", "scaffold")

	s := Scaffold{}

	err := s.Run(testRootDir)
	require.NoError(t, err)

	assert.DirExists(t, filepath.Join(testRootDir))
	assert.FileExists(t, filepath.Join(testRootDir, "Policy.yaml"))

	assert.DirExists(t, filepath.Join(testRootDir, "updatecli.d"))
	assert.FileExists(t, filepath.Join(testRootDir, "updatecli.d", "_scm.bitbucket.yaml"))
	assert.FileExists(t, filepath.Join(testRootDir, "updatecli.d", "_scm.github.yaml"))
	assert.FileExists(t, filepath.Join(testRootDir, "updatecli.d", "_scm.gitea.yaml"))
	assert.FileExists(t, filepath.Join(testRootDir, "updatecli.d", "_scm.gitlab.yaml"))
	assert.FileExists(t, filepath.Join(testRootDir, "updatecli.d", "_scm.stash.yaml"))
	assert.FileExists(t, filepath.Join(testRootDir, "updatecli.d", "_scm.tangled.yaml"))
	assert.FileExists(t, filepath.Join(testRootDir, "updatecli.d", "default.example.yaml"))

	assert.FileExists(t, filepath.Join(testRootDir, "README.md"))

	assert.FileExists(t, filepath.Join(testRootDir, "values.yaml"))

	assert.FileExists(t, filepath.Join(testRootDir, "CHANGELOG.md"))

	// Cleanup after test
	os.RemoveAll(testRootDir)
}

func TestTangledScaffoldEscapesScalarValues(t *testing.T) {
	t.Setenv("TANGLED_SSH_KEY", "key'line")
	fields := map[string]string{
		"owner": "O'Brien", "repository": "repo: #one", "branch": "branch'one",
		"knot": "knot: #one", "sshkeypath": "path'one", "user": "O'Brien",
		"email": "mail'one@example.com", "pds": "https://pds.example/#one",
		"apiurl":   "https://api.example.org/path#one",
		"username": "user'one",
	}
	values := map[string]interface{}{"enabled": true, "kind": "tangled", "sshkeyenv": "TANGLED_SSH_KEY"}
	for key, value := range fields {
		values[key] = value
	}
	tmpl := config.Template{Values: map[string]interface{}{"scm": values}}
	rendered, err := tmpl.NewStringTemplate([]byte(assetScmTangledPartialConfig))
	require.NoError(t, err)
	var manifest struct {
		SCMs map[string]struct {
			Spec map[string]string `yaml:"spec"`
		} `yaml:"scms"`
		Actions map[string]struct {
			Spec map[string]string `yaml:"spec"`
		} `yaml:"actions"`
	}
	require.NoError(t, yaml.Unmarshal(rendered, &manifest))
	for _, key := range []string{"owner", "repository", "apiurl", "branch", "knot", "sshkeypath", "user", "email"} {
		assert.Equal(t, fields[key], manifest.SCMs["default"].Spec[key], key)
	}
	assert.Equal(t, "key'line", manifest.SCMs["default"].Spec["sshkey"])
	for _, key := range []string{"pds", "username"} {
		assert.Equal(t, fields[key], manifest.Actions["default"].Spec[key], key)
	}
	_, hasPassword := manifest.Actions["default"].Spec["password"]
	assert.False(t, hasPassword, "the app password stays in UPDATECLI_TANGLED_APP_PASSWORD")

	// Without a username, the action reads UPDATECLI_TANGLED_USERNAME.
	delete(values, "username")
	rendered, err = tmpl.NewStringTemplate([]byte(assetScmTangledPartialConfig))
	require.NoError(t, err)
	manifest.Actions = nil
	require.NoError(t, yaml.Unmarshal(rendered, &manifest))
	_, hasUsername := manifest.Actions["default"].Spec["username"]
	assert.False(t, hasUsername)
}
