package file

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// newManifestPathFixture returns a checkout and the location of a manifest whose
// directory holds an asset.
func newManifestPathFixture(t *testing.T) (checkout string, manifest pathresolver.ManifestAssets) {
	t.Helper()

	checkout = t.TempDir()
	policy := t.TempDir()
	manifest = pathresolver.ManifestAssets{Dir: filepath.Join(policy, "updatecli.d"), Root: policy}

	require.NoError(t, os.MkdirAll(filepath.Join(policy, "assets"), 0o700))
	require.NoError(t, os.MkdirAll(manifest.Dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(policy, "assets", "template.tmpl"), []byte("version={{ .source }}\n"), 0o600))

	return checkout, manifest
}

// TestFile_TargetManifestPath checks that a target reads its template from a "manifest://"
// path, but never writes to one.
func TestFile_TargetManifestPath(t *testing.T) {
	t.Run("template is read", func(t *testing.T) {
		checkout, manifest := newManifestPathFixture(t)
		mockSCM := &scm.MockScm{WorkingDir: checkout}

		f, err := New(Spec{File: "output.txt", Template: "manifest://../assets/template.tmpl", ForceCreate: true})
		require.NoError(t, err)

		resolver := pathresolver.New(mockSCM, "", manifest).ForTarget()
		require.NoError(t, f.Target(context.Background(), "1.2.3", mockSCM, resolver, false, &result.Target{}))

		got, err := os.ReadFile(filepath.Join(checkout, "output.txt"))
		require.NoError(t, err)
		assert.Equal(t, "version=1.2.3\n", string(got))
	})

	t.Run("file is not written", func(t *testing.T) {
		checkout, manifest := newManifestPathFixture(t)
		mockSCM := &scm.MockScm{WorkingDir: checkout}
		asset := filepath.Join(manifest.Root, "assets", "template.tmpl")

		f, err := New(Spec{File: "manifest://../assets/template.tmpl", Content: "overwritten"})
		require.NoError(t, err)

		resolver := pathresolver.New(mockSCM, "", manifest).ForTarget()
		err = f.Target(context.Background(), "", mockSCM, resolver, false, &result.Target{})
		require.ErrorContains(t, err, "a target cannot write")

		got, err := os.ReadFile(asset)
		require.NoError(t, err)
		assert.Equal(t, "version={{ .source }}\n", string(got))
	})
}

// TestFile_SourceManifestPath checks that a source reads a "manifest://" path, but not
// with searchpattern.
func TestFile_SourceManifestPath(t *testing.T) {
	checkout, manifest := newManifestPathFixture(t)
	resolver := pathresolver.New(&scm.MockScm{WorkingDir: checkout}, "", manifest)

	f, err := New(Spec{File: "manifest://../assets/template.tmpl"})
	require.NoError(t, err)

	gotResult := result.Source{}
	require.NoError(t, f.Source(context.Background(), resolver, &gotResult))
	assert.Equal(t, "version={{ .source }}\n", gotResult.Information)

	for _, spec := range []Spec{
		{File: "manifest://../assets/*.tmpl", SearchPattern: true},
		{Files: []string{"manifest://../assets/*.tmpl"}, SearchPattern: true},
	} {
		f, err := New(spec)
		require.NoError(t, err)

		_, _, err = f.Condition(context.Background(), "", nil, resolver)
		require.ErrorContains(t, err, "\"searchpattern\" does not accept")
	}
}
