package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/source"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// newManifestPathConfig returns a manifest whose single source reads the file at path.
func newManifestPathConfig(path string) Config {
	return Config{
		Spec: Spec{
			Name: "manifest paths",
			Sources: map[string]source.Config{
				"version": {
					ResourceConfig: resource.ResourceConfig{
						Name: "Read version",
						Kind: "file",
						Spec: map[string]any{"file": path},
					},
				},
			},
		},
	}
}

// TestUpdate_ManifestPathInjected checks that a runtime value cannot turn a path into a
// "manifest://" path, while one written in the manifest is kept.
func TestUpdate_ManifestPathInjected(t *testing.T) {
	sourceOutput := func(output string) context {
		return context{Sources: map[string]mockSourceContext{"default": {Output: output}}}
	}

	t.Run("prefix produced at runtime", func(t *testing.T) {
		config := newManifestPathConfig(`{{ pipeline "Sources.default.Output" }}`)

		err := config.Update(sourceOutput("manifest://../.git/config"))
		require.ErrorContains(t, err, "must be written in the manifest")
	})

	t.Run("prefix written in the manifest", func(t *testing.T) {
		config := newManifestPathConfig(`manifest://assets/{{ pipeline "Sources.default.Output" }}`)

		require.NoError(t, config.Update(sourceOutput("VERSION")))
		assert.Equal(t, "manifest://assets/VERSION", config.Spec.Sources["version"].Spec.(map[string]any)["file"])

		// A second rendering, as each resource of the pipeline triggers, keeps it.
		require.NoError(t, config.Update(sourceOutput("VERSION")))
	})

	t.Run("prefix dropped by a template", func(t *testing.T) {
		config := newManifestPathConfig(`{{ if false }}manifest://{{ end }}{{ pipeline "Sources.default.Output" }}`)

		err := config.Update(sourceOutput("manifest://../.git/config"))
		require.ErrorContains(t, err, "sources.version.spec.file: a \"manifest://\" path must be written in the manifest")
	})

	t.Run("prefix within a runtime value", func(t *testing.T) {
		config := newManifestPathConfig(`assets/{{ pipeline "Sources.default.Output" }}`)

		require.NoError(t, config.Update(sourceOutput("see manifest://x")))
	})
}

// TestCheckInjectedManifestPaths checks that only a value newly starting with the prefix
// is refused, wherever it sits and however YAML spells it.
func TestCheckInjectedManifestPaths(t *testing.T) {
	before := []byte("files:\n  - x\n  - manifest://y\n")

	require.NoError(t, checkInjectedManifestPaths(before, []byte("files:\n  - x\n  - manifest://z\n")))
	require.NoError(t, checkInjectedManifestPaths(before, []byte("files:\n  - x\n")))

	// A path the author wrote under a non-string key is kept.
	withIntKey := []byte("spec:\n  1: manifest://y\n")
	require.NoError(t, checkInjectedManifestPaths(withIntKey, withIntKey))

	for _, after := range []string{
		"files:\n  - manifest://x\n  - manifest://y\n",
		"files:\n  - x\n  - manifest://y\n  - manifest://z\n",
		"files:\n  - x\n  - manifest://y\nfile: manifest://z\n",
		"files:\n  - \"\\u006danifest://x\"\n  - manifest://y\n",
		"files:\n  - x\n  - manifest://y\nspec:\n  1: manifest://z\n",
		"files:\n  - x\n  - manifest://y\nspec: {true: {file: manifest://z}}\n",
	} {
		err := checkInjectedManifestPaths(before, []byte(after))
		require.ErrorContains(t, err, "must be written in the manifest", after)
	}
}

// TestConfig_ManifestAssetsStopsAtHome checks that a git repository holding the home
// directory, such as one tracking dotfiles, does not become the manifest root.
func TestConfig_ManifestAssetsStopsAtHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the home directory is read from USERPROFILE on Windows")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".git"), 0o755))

	manifestDir := filepath.Join(home, "work", "updatecli.d")
	require.NoError(t, os.MkdirAll(manifestDir, 0o755))

	got := (&Config{filename: filepath.Join(manifestDir, "default.yaml")}).ManifestAssets()
	assert.Equal(t, manifestDir, got.Root)

	// A repository below the home directory is still found.
	require.NoError(t, os.Mkdir(filepath.Join(home, "work", ".git"), 0o755))

	got = (&Config{filename: filepath.Join(manifestDir, "default.yaml")}).ManifestAssets()
	assert.Equal(t, filepath.Join(home, "work"), got.Root)
}

// TestConfig_ManifestAssetsStopsAtHomeSymlink checks that the home directory is recognized
// when the manifest path reaches it through a symlink.
func TestConfig_ManifestAssetsStopsAtHomeSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the home directory is read from USERPROFILE on Windows")
	}

	base := t.TempDir()
	home := filepath.Join(base, "home")
	require.NoError(t, os.Mkdir(home, 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(home, ".git"), 0o755))

	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(home, link))
	t.Setenv("HOME", home)

	manifestDir := filepath.Join(link, "work", "updatecli.d")
	require.NoError(t, os.MkdirAll(manifestDir, 0o755))

	got := (&Config{filename: filepath.Join(manifestDir, "default.yaml")}).ManifestAssets()
	assert.Equal(t, pathresolver.ManifestAssets{Dir: manifestDir, Root: manifestDir}, got)

	// A repository below the home directory is still found, spelled as the manifest is.
	require.NoError(t, os.Mkdir(filepath.Join(link, "work", ".git"), 0o755))

	got = (&Config{filename: filepath.Join(manifestDir, "default.yaml")}).ManifestAssets()
	assert.Equal(t, pathresolver.ManifestAssets{Dir: manifestDir, Root: filepath.Join(link, "work")}, got)
}
