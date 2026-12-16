package pipeline

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/pipeline/action"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
	"github.com/updatecli/updatecli/pkg/core/reports"
)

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

func TestCanReconcileAction(t *testing.T) {
	p := Pipeline{Targets: map[string]target.Target{
		"rename": {Config: target.Config{DependsOnChange: true}},
		"other":  {},
	}}
	success := []string{"version"}
	assert.False(t, p.canReconcileAction(success, nil, nil), "push disabled")
	p.Options.Target.Push = true
	p.Options.Target.DryRun = true
	assert.False(t, p.canReconcileAction(success, nil, nil))
	p.Options.Target.DryRun = false
	assert.True(t, p.canReconcileAction(success, nil, nil))
	assert.True(t, p.canReconcileAction(success, []string{"rename"}, nil))
	assert.False(t, p.canReconcileAction(success, []string{"other"}, nil))
	assert.False(t, p.canReconcileAction(nil, []string{"rename"}, nil))
	assert.False(t, p.canReconcileAction(success, nil, []string{"other"}))
}

func TestRecoveryKeyDistinguishesActions(t *testing.T) {
	first := recoveryKey("scm", "pipeline", "bot-one")
	assert.Equal(t, first, recoveryKey("scm", "pipeline", "bot-one"))
	assert.NotEqual(t, first, recoveryKey("scm", "pipeline", "bot-two"))
}

type mockRecoveryHandler struct {
	mockActionHandler
	checkErr     error
	reconcileErr error
	checks       int
	reconciles   int
}

func (m *mockRecoveryHandler) CheckActionExist(context.Context, *reports.Action) error {
	m.checks++
	return m.checkErr
}

func (m *mockRecoveryHandler) ReconcileAction(context.Context, *reports.Action) (bool, error) {
	m.reconciles++
	return false, m.reconcileErr
}

type mockPublishedChangesSCM struct {
	mockBranchScm
	head string
}

func (m *mockPublishedChangesSCM) PublishedChanges() (string, string, []string, error) {
	return "base", m.head, nil, nil
}

func TestReconcileNoChangeAction(t *testing.T) {
	lookupErr := errors.New("lookup unavailable")
	for _, tt := range []struct {
		name       string
		head       string
		wantErr    error
		wantChecks int
		wantRetry  int
	}{
		{name: "read-only lookup failure does not fail apply", wantChecks: 1},
		{name: "pending publication failure fails apply", head: "commit", wantErr: lookupErr, wantRetry: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := &mockRecoveryHandler{checkErr: lookupErr, reconcileErr: lookupErr}
			sc := &mockPublishedChangesSCM{head: tt.head}
			a := action.Action{Handler: handler, Scm: &scm.Scm{Handler: sc}}
			_, err := reconcileNoChangeAction(context.Background(), &a, handler)
			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}
			assert.Equal(t, tt.wantChecks, handler.checks)
			assert.Equal(t, tt.wantRetry, handler.reconciles)
		})
	}
}
