package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/pipeline"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

func TestCheckLocalCheckout(t *testing.T) {
	localCheckout, err := scm.NewLocalCheckout("/work/updatecli", gitgeneric.MockGit{Remotes: map[string]string{
		"origin": "https://github.com/updatecli/updatecli.git",
	}})
	require.NoError(t, err)

	newPipeline := func(t *testing.T, url string) *pipeline.Pipeline {
		t.Helper()
		p := &pipeline.Pipeline{}
		require.NoError(t, p.Init(&config.Config{Spec: config.Spec{
			PipelineID: url,
			SCMs: map[string]scm.Config{"default": {
				Kind: "git",
				Spec: map[string]interface{}{"url": url, "branch": "main"},
			}},
		}}, pipeline.Options{LocalCheckout: localCheckout}))
		return p
	}

	t.Run("without local checkout", func(t *testing.T) {
		assert.NoError(t, (&Engine{}).checkLocalCheckout())
	})

	t.Run("an scm matches", func(t *testing.T) {
		e := Engine{Pipelines: []*pipeline.Pipeline{
			newPipeline(t, "https://github.com/updatecli/website.git"),
			newPipeline(t, "git@github.com:updatecli/updatecli.git"),
		}}
		e.Options.Pipeline.LocalCheckout = localCheckout
		assert.NoError(t, e.checkLocalCheckout())
	})

	t.Run("no manifest", func(t *testing.T) {
		e := Engine{}
		e.Options.Pipeline.LocalCheckout = localCheckout
		assert.ErrorContains(t, e.checkLocalCheckout(), "no manifest loaded declares any scm")
	})

	t.Run("no manifest declares an scm", func(t *testing.T) {
		p := &pipeline.Pipeline{}
		require.NoError(t, p.Init(&config.Config{Spec: config.Spec{PipelineID: "no-scm"}}, pipeline.Options{LocalCheckout: localCheckout}))

		e := Engine{Pipelines: []*pipeline.Pipeline{p}}
		e.Options.Pipeline.LocalCheckout = localCheckout
		assert.ErrorContains(t, e.checkLocalCheckout(), "no manifest loaded declares any scm")
	})

	t.Run("no scm matches", func(t *testing.T) {
		e := Engine{Pipelines: []*pipeline.Pipeline{newPipeline(t, "https://github.com/updatecli/website.git")}}
		e.Options.Pipeline.LocalCheckout = localCheckout
		assert.ErrorContains(t, e.checkLocalCheckout(), `no scm describes the git repository of the local checkout "/work/updatecli"`)
	})
}
