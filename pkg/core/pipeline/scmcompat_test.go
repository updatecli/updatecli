package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/pipeline/condition"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/source"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
)

// TestTangledRejectsGoGitV5Resources checks that resources reading the checkout with go-git
// v5 can't use a tangled scm, while other resources and other scm kinds still can.
func TestTangledRejectsGoGitV5Resources(t *testing.T) {
	scms := map[string]scm.Config{
		"tangled": {Kind: "tangled", Spec: map[string]interface{}{"owner": "did:plc:owner", "repository": "project"}},
		"git":     gitScm("https://github.com/updatecli/updatecli.git", "main"),
	}
	resourceConfig := func(kind, scmID string) resource.ResourceConfig {
		return resource.ResourceConfig{Kind: kind, SCMID: scmID, Spec: map[string]interface{}{}}
	}

	testData := []struct {
		name          string
		spec          config.Spec
		expectedError string
	}{
		{
			name:          "gittag source",
			spec:          config.Spec{Sources: map[string]source.Config{"tag": {ResourceConfig: resourceConfig("gittag", "tangled")}}},
			expectedError: `source "tag" of kind "gittag" can't use the scm "tangled" of kind "tangled"`,
		},
		{
			name:          "gitbranch condition",
			spec:          config.Spec{Conditions: map[string]condition.Config{"branch": {ResourceConfig: resourceConfig("gitbranch", "tangled")}}},
			expectedError: `condition "branch" of kind "gitbranch" can't use the scm "tangled" of kind "tangled"`,
		},
		{
			name:          "gitcommit target",
			spec:          config.Spec{Targets: map[string]target.Config{"commit": {ResourceConfig: resourceConfig("gitcommit", "tangled")}}},
			expectedError: `target "commit" of kind "gitcommit" can't use the scm "tangled" of kind "tangled"`,
		},
		{
			name: "gittag with a git scm",
			spec: config.Spec{Sources: map[string]source.Config{"tag": {ResourceConfig: resourceConfig("gittag", "git")}}},
		},
		{
			name: "file target with a tangled scm",
			spec: config.Spec{Targets: map[string]target.Config{"file": {ResourceConfig: resourceConfig("file", "tangled")}}},
		},
	}

	for _, tt := range testData {
		t.Run(tt.name, func(t *testing.T) {
			tt.spec.PipelineID = "pipeline-id"
			tt.spec.SCMs = scms
			p := Pipeline{}
			err := p.Init(&config.Config{Spec: tt.spec}, Options{})
			if tt.expectedError == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expectedError)
		})
	}
}
