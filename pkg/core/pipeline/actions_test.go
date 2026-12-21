package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/pipeline/action"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
	"github.com/updatecli/updatecli/pkg/core/reports"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/autodiscovery/githubaction"
	"go.yaml.in/yaml/v4"
)

func TestGitHubActionTitle(t *testing.T) {
	tests := []struct {
		uses   string
		source string
		ref    string
	}{
		{"actions/checkout@v4", "release", "v4.2.2"},
		{"https://data.forgejo.org/actions/checkout@v4", "tag", "v4.4.0"},
		{"actions/checkout@main", "branch", "main"},
	}
	for _, tt := range tests {
		t.Run(tt.source, func(t *testing.T) {
			dir := t.TempDir()
			workflow := "runs:\n  using: composite\n  steps:\n    - uses: " + tt.uses + "\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, "action.yml"), []byte(workflow), 0o600))
			crawler, err := githubaction.New(githubaction.Spec{}, dir, "default", "pr")
			require.NoError(t, err)
			manifests, err := crawler.DiscoverManifests()
			require.NoError(t, err)
			require.Len(t, manifests, 1)

			var cfg config.Config
			require.NoError(t, yaml.Unmarshal(manifests[0], &cfg.Spec))
			cfg.Spec.SCMs = map[string]scm.Config{"default": typedGithubSpec("")}
			pr := cfg.Spec.Actions["pr"]
			pr.Kind = "github/pullrequest"
			pr.ScmID = "default"
			cfg.Spec.Actions["pr"] = pr

			p := Pipeline{}
			require.NoError(t, p.Init(&cfg, Options{}))
			// The pipeline is rendered once before any source has run.
			require.NoError(t, p.Update())

			s := p.Sources[tt.source]
			s.Output = tt.ref
			s.Result.Result = result.SUCCESS
			p.Sources[tt.source] = s
			require.NoError(t, p.Update())
			name, _, _ := strings.Cut(tt.uses, "@")
			assert.Equal(t, "deps: update "+name+" to "+tt.ref, p.Actions["pr"].Title)
		})
	}
}

type mockActionHandler struct {
	cleanCounter int
}

func (m *mockActionHandler) CreateAction(ctx context.Context, report *reports.Action, resetDescription bool) error {
	return nil
}

func (m *mockActionHandler) CleanAction(ctx context.Context, report *reports.Action) error {
	m.cleanCounter++
	return nil
}

func (m *mockActionHandler) CheckActionExist(ctx context.Context, report *reports.Action) error {
	return nil
}

func TestRunCleanActions(t *testing.T) {
	testdata := []struct {
		name string
		// published reports if the action has been created or updated by the current execution
		published bool
		dryRun    bool
		// expectedCleanCounter reports how many times the action cleanup ran
		expectedCleanCounter int
	}{
		{
			name:                 "action opened by a previous execution must be cleaned",
			expectedCleanCounter: 1,
		},
		{
			/*
				An action published by the current execution must not be cleaned by that
				same execution as the cleanup relies on remote information which may not
				reflect yet what Updatecli just published.
			*/
			name:                 "action published by the current execution must not be cleaned",
			published:            true,
			expectedCleanCounter: 0,
		},
		{
			name:                 "nothing is cleaned while running in dry run",
			dryRun:               true,
			expectedCleanCounter: 0,
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			handler := mockActionHandler{}

			p := Pipeline{
				Name: "test",
				Targets: map[string]target.Target{
					"default": {},
				},
				Actions: map[string]action.Action{
					"default": {
						Handler:   &handler,
						Published: tt.published,
					},
				},
			}
			p.Options.Target.DryRun = tt.dryRun

			gotErr := p.RunCleanActions(context.Background(), map[string]bool{})

			require.NoError(t, gotErr)
			assert.Equal(t, tt.expectedCleanCounter, handler.cleanCounter)
		})
	}
}

// mockBranchScm implements the scm methods a cleanup key is built from.
type mockBranchScm struct {
	scm.ScmHandler
	workingBranch string
}

func (m *mockBranchScm) GetURL() string { return "https://github.com/updatecli/updatecli.git" }

func (m *mockBranchScm) GetBranches() (string, string, string) {
	return "main", m.workingBranch, "main"
}

func TestRunCleanActionsOncePerPullRequest(t *testing.T) {
	newPipeline := func(handler action.ActionHandler, workingBranch string) *Pipeline {
		var scmHandler scm.ScmHandler = &mockBranchScm{workingBranch: workingBranch}
		return &Pipeline{
			Targets: map[string]target.Target{"default": {}},
			Actions: map[string]action.Action{"default": {
				Config:  action.Config{Kind: "github/pullrequest"},
				Scm:     &scm.Scm{Handler: scmHandler},
				Handler: handler,
			}},
		}
	}

	handler := mockActionHandler{}
	handled := map[string]bool{}
	for _, workingBranch := range []string{"updatecli_a", "updatecli_a", "updatecli_b"} {
		p := newPipeline(&handler, workingBranch)
		require.NoError(t, p.RunCleanActions(context.Background(), handled))
	}
	assert.Equal(t, 2, handler.cleanCounter, "pipelines sharing a working branch clean its pull request once")

	published := newPipeline(&handler, "updatecli_c")
	handled[published.Actions["default"].CleanupKey()] = true
	require.NoError(t, published.RunCleanActions(context.Background(), handled))
	assert.Equal(t, 2, handler.cleanCounter, "a pull request published during this execution isn't cleaned")
}

// mockRecoverer is an action able to publish work pushed by a previous execution.
type mockRecoverer struct {
	mockActionHandler
	checked, recovered int
	report             reports.Action
}

func (m *mockRecoverer) CheckActionExist(ctx context.Context, report *reports.Action) error {
	m.checked++
	return nil
}

func (m *mockRecoverer) RecoverAction(ctx context.Context, report *reports.Action) (bool, error) {
	m.recovered++
	m.report = *report
	return true, nil
}

func TestCheckExistingActionRecovers(t *testing.T) {
	testdata := []struct {
		name              string
		dryRun, push      bool
		expectedChecked   int
		expectedRecovered int
	}{
		{name: "apply recovers", push: true, expectedRecovered: 1},
		{name: "dry run only checks", dryRun: true, push: true, expectedChecked: 1},
		{name: "apply without push only checks", expectedChecked: 1},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			handler := mockRecoverer{}
			p := Pipeline{
				Name:    "Update Go",
				Config:  &config.Config{Spec: config.Spec{Name: "Update Go"}},
				Actions: map[string]action.Action{},
			}
			p.Options.Target.DryRun = tt.dryRun
			p.Options.Target.Push = tt.push

			a := action.Action{Title: "Bump Go", Handler: &handler}
			p.checkExistingAction(context.Background(), "default", &a)

			assert.Equal(t, tt.expectedChecked, handler.checked)
			assert.Equal(t, tt.expectedRecovered, handler.recovered)
			assert.Equal(t, tt.expectedRecovered == 1, a.Published, "a recovered action isn't cleaned up by the same execution")
			if tt.expectedRecovered == 1 {
				assert.Equal(t, "Bump Go", handler.report.Title)
				assert.Equal(t, "Update Go", handler.report.PipelineTitle)
				assert.Equal(t, p.actionReportID(), handler.report.ID)
				assert.True(t, p.Actions["default"].Published)
			}
		})
	}

	// Other actions keep checking, even on apply.
	handler := mockActionHandler{}
	p := Pipeline{Config: &config.Config{}, Actions: map[string]action.Action{}}
	p.Options.Target.Push = true
	a := action.Action{Handler: &handler}
	p.checkExistingAction(context.Background(), "default", &a)
	assert.False(t, a.Published)
}
