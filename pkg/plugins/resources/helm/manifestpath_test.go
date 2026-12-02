package helm

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// TestChart_TargetRejectsManifestPath checks that a chart named with a "manifest://" path
// is refused before anything reads or writes it.
func TestChart_TargetRejectsManifestPath(t *testing.T) {
	c, err := New(Spec{Name: "manifest://charts/foo", Key: "$.image.tag", VersionIncrement: "minor"})
	require.NoError(t, err)

	mockSCM := &scm.MockScm{WorkingDir: t.TempDir()}
	resolver := pathresolver.New(mockSCM, "", pathresolver.ManifestAssets{Dir: t.TempDir()}).ForTarget()

	err = c.Target(context.Background(), "1.0.0", mockSCM, resolver, true, &result.Target{})
	require.ErrorContains(t, err, "a target cannot write")
}
