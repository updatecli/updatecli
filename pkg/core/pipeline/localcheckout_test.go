package pipeline

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/action"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

func gitScm(url, branch string) scm.Config {
	return scm.Config{
		Kind: "git",
		Spec: map[string]interface{}{"url": url, "branch": branch},
	}
}

// TestLocalCheckoutScms checks that every scm describing the repository of the local
// checkout reads it, whatever its branch, from Init and after Update rebuilds the scms,
// while any other scm keeps its clone.
func TestLocalCheckoutScms(t *testing.T) {
	localCheckout, err := scm.NewLocalCheckout("/work/updatecli", gitgeneric.MockGit{Remotes: map[string]string{
		"origin": "git@github.com:updatecli/updatecli.git",
	}})
	require.NoError(t, err)

	manifest := &config.Config{
		Spec: config.Spec{
			Name:       "local checkout",
			PipelineID: "pipeline-id",
			SCMs: map[string]scm.Config{
				"main":    gitScm("https://github.com/updatecli/updatecli.git", "main"),
				"release": gitScm("https://github.com/updatecli/updatecli.git", "release-1.x"),
				"website": gitScm("https://github.com/updatecli/website.git", "main"),
			},
		},
	}

	var out bytes.Buffer
	previous := log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(previous) })

	p := Pipeline{}
	require.NoError(t, p.Init(manifest, Options{LocalCheckout: localCheckout}))

	check := func() {
		t.Helper()
		assert.True(t, scm.IsLocalCheckout(p.SCMs["main"].Handler))
		assert.True(t, scm.IsLocalCheckout(p.SCMs["release"].Handler), "the branch is ignored")
		assert.Equal(t, "/work/updatecli", p.SCMs["release"].Handler.GetDirectory())
		assert.False(t, scm.IsLocalCheckout(p.SCMs["website"].Handler), "another repository is cloned")
		assert.True(t, p.UsesLocalCheckout())
	}

	check()
	assert.Contains(t, out.String(), `scm "main"`)
	assert.Contains(t, out.String(), `scm "release"`)
	assert.NotContains(t, out.String(), `scm "website"`)

	require.NoError(t, p.Update())
	check()
}

func TestWithoutLocalCheckout(t *testing.T) {
	manifest := &config.Config{
		Spec: config.Spec{
			PipelineID: "pipeline-id",
			SCMs:       map[string]scm.Config{"main": gitScm("https://github.com/updatecli/updatecli.git", "main")},
		},
	}

	p := Pipeline{}
	require.NoError(t, p.Init(manifest, Options{}))

	assert.False(t, scm.IsLocalCheckout(p.SCMs["main"].Handler))
	assert.False(t, p.UsesLocalCheckout())
}

// TestLocalCheckoutKeepsActions checks that an action still reaches the scm kind it needs,
// such as github for a pull request, when that scm reads the local checkout.
func TestLocalCheckoutKeepsActions(t *testing.T) {
	localCheckout, err := scm.NewLocalCheckout("/work/updatecli", gitgeneric.MockGit{Remotes: map[string]string{
		"origin": "git@github.com:updatecli/updatecli.git",
	}})
	require.NoError(t, err)

	manifest := &config.Config{
		Spec: config.Spec{
			PipelineID: "pipeline-id",
			SCMs:       map[string]scm.Config{"default": typedGithubSpec("")},
			Actions: map[string]action.Config{"default": {
				Kind:  "github/pullrequest",
				ScmID: "default",
			}},
		},
	}

	p := Pipeline{}
	require.NoError(t, p.Init(manifest, Options{LocalCheckout: localCheckout}))
	require.True(t, scm.IsLocalCheckout(p.SCMs["default"].Handler))
	assert.NotNil(t, p.Actions["default"].Handler)

	require.NoError(t, p.Update())
	assert.NotNil(t, p.Actions["default"].Handler)
}

// TestLocalCheckoutSkipsShellTargets checks that a shell target never runs its command in the
// local checkout, and warns about it, while a shell target of a cloned scm still runs.
func TestLocalCheckoutSkipsShellTargets(t *testing.T) {
	localCheckout, err := scm.NewLocalCheckout("/work/updatecli", gitgeneric.MockGit{Remotes: map[string]string{
		"origin": "git@github.com:updatecli/updatecli.git",
	}})
	require.NoError(t, err)

	shellTarget := func(scmID string) target.Config {
		return target.Config{ResourceConfig: resource.ResourceConfig{
			Name:  "go mod tidy",
			Kind:  "shell",
			SCMID: scmID,
			Spec:  map[string]interface{}{"command": "touch should-not-exist"},
		}}
	}

	manifest := &config.Config{
		Spec: config.Spec{
			PipelineID: "pipeline-id",
			SCMs: map[string]scm.Config{
				"local":  gitScm("https://github.com/updatecli/updatecli.git", "main"),
				"cloned": gitScm("https://github.com/updatecli/website.git", "main"),
			},
			Targets: map[string]target.Config{
				"local":  shellTarget("local"),
				"cloned": shellTarget("cloned"),
			},
		},
	}

	var out bytes.Buffer
	previous := log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(previous) })

	p := Pipeline{}
	require.NoError(t, p.Init(manifest, Options{LocalCheckout: localCheckout, Target: target.Options{DryRun: true}}))

	r, changed, err := p.RunTarget(context.Background(), "local", nil)
	require.NoError(t, err)
	assert.Equal(t, result.SKIPPED, r)
	assert.False(t, changed)
	assert.Contains(t, p.Targets["local"].Result.Description, "local checkout")
	assert.Contains(t, out.String(), `shell target "local" skipped`)

	cloned := p.Targets["cloned"]
	assert.False(t, skipLocalCheckoutShellTarget("cloned", &cloned), "a cloned scm is not the local checkout")
}
