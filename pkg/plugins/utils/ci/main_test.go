package ci

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func clearCIEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"JENKINS_URL", "GITLAB_CI", "FORGEJO_ACTIONS", "GITEA_ACTIONS", "GITHUB_ACTION",
		"ACTIONS_RUNNER_DEBUG", "ACTIONS_STEP_DEBUG", "CI_DEBUG_TRACE",
	} {
		t.Setenv(key, "")
	}
}

func TestNew(t *testing.T) {
	clearCIEnv(t)

	tests := []struct {
		name    string
		env     map[string]string
		expect  CIEngine
		wantErr error
	}{
		{
			name: "Jenkins",
			env: map[string]string{
				"JENKINS_URL": "http://example.com",
			},
			expect: Jenkins{},
		},
		{
			name: "GitLab CI",
			env: map[string]string{
				"GITLAB_CI": "http://example.com",
			},
			expect: GitLabCi{},
		},
		{
			name: "GitHub Actions",
			env: map[string]string{
				"GITHUB_ACTION": "http://example.com",
			},
			expect: GitHubActions{},
		},
		{
			name: "Gitea Actions",
			env: map[string]string{
				"GITEA_ACTIONS": "true",
				"GITHUB_ACTION": "http://example.com",
			},
			expect: GiteaActions{},
		},
		{
			name: "Forgejo Actions",
			env: map[string]string{
				"FORGEJO_ACTIONS": "true",
				"GITEA_ACTIONS":   "true",
				"GITHUB_ACTION":   "__run",
			},
			expect: ForgejoActions{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			got, gotErr := New()

			if tt.wantErr != nil {
				assert.Equal(t, tt.wantErr, gotErr)
				return
			}

			require.NoError(t, gotErr)
			assert.Equal(t, tt.expect, got)
		})
	}
}

func TestGiteaActionsURL(t *testing.T) {
	t.Setenv("GITHUB_SERVER_URL", "https://gitea.example.com")
	t.Setenv("GITHUB_REPOSITORY", "updatecli/updatecli")
	t.Setenv("GITHUB_RUN_NUMBER", "42")

	assert.Equal(t, "https://gitea.example.com/updatecli/updatecli/actions/runs/42?by_index=1", GiteaActions{}.URL())
}

func TestForgejoActionsURL(t *testing.T) {
	t.Setenv("FORGEJO_SERVER_URL", "https://forgejo.example.com/git/")
	t.Setenv("FORGEJO_REPOSITORY", "updatecli/updatecli")
	t.Setenv("FORGEJO_RUN_ID", "117195")
	t.Setenv("FORGEJO_RUN_NUMBER", "9384")
	t.Setenv("GITHUB_SERVER_URL", "")
	t.Setenv("GITHUB_REPOSITORY", "acme/demo")
	t.Setenv("GITHUB_RUN_NUMBER", "42")

	assert.Equal(t, "https://forgejo.example.com/git/updatecli/updatecli/actions/runs/9384?by_index=1", ForgejoActions{}.URL())

	t.Setenv("GITHUB_SERVER_URL", "https://git.example.com/code/")
	assert.Equal(t, "https://git.example.com/code/updatecli/updatecli/actions/runs/9384?by_index=1", ForgejoActions{}.URL())

	t.Setenv("FORGEJO_RUN_NUMBER", "")
	assert.Equal(t, "https://git.example.com/code/updatecli/updatecli/actions/runs/42?by_index=1", ForgejoActions{}.URL())

	t.Setenv("FORGEJO_SERVER_URL", "")
	t.Setenv("FORGEJO_REPOSITORY", "")
	assert.Equal(t, "https://git.example.com/code/acme/demo/actions/runs/42?by_index=1", ForgejoActions{}.URL())
}

func TestIsDebug(t *testing.T) {
	clearCIEnv(t)

	tests := []struct {
		env             map[string]string
		expect          CIEngine
		name            string
		expectedIsDebug bool
	}{
		{
			name: "GitHub Actions",
			env: map[string]string{
				"GITHUB_ACTION": "http://example.com",
			},
			expect:          GitHubActions{},
			expectedIsDebug: false,
		},
		{
			name: "GitHub Actions - ACTIONS_RUNNER_DEBUG set to true",
			env: map[string]string{
				"GITHUB_ACTION":        "http://example.com",
				"ACTIONS_RUNNER_DEBUG": "true",
			},
			expect:          GitHubActions{},
			expectedIsDebug: true,
		},
		{
			name: "GitHub Actions - ACTIONS_STEP_DEBUG set to true",
			env: map[string]string{
				"GITHUB_ACTION":      "http://example.com",
				"ACTIONS_STEP_DEBUG": "true",
			},
			expect:          GitHubActions{},
			expectedIsDebug: true,
		},
		{
			name: "GitHub Actions - Both variables set to true",
			env: map[string]string{
				"GITHUB_ACTION":        "http://example.com",
				"ACTIONS_RUNNER_DEBUG": "true",
				"ACTIONS_STEP_DEBUG":   "true",
			},
			expect:          GitHubActions{},
			expectedIsDebug: true,
		},
		{
			name: "GitHub Actions - ACTIONS_RUNNER_DEBUG set to false, ACTIONS_STEP_DEBUG set to true",
			env: map[string]string{
				"GITHUB_ACTION":        "http://example.com",
				"ACTIONS_RUNNER_DEBUG": "false",
				"ACTIONS_STEP_DEBUG":   "true",
			},
			expect:          GitHubActions{},
			expectedIsDebug: true,
		},
		{
			name: "GitHub Actions - ACTIONS_RUNNER_DEBUG set to true, ACTIONS_STEP_DEBUG set to false",
			env: map[string]string{
				"GITHUB_ACTION":        "http://example.com",
				"ACTIONS_RUNNER_DEBUG": "true",
				"ACTIONS_STEP_DEBUG":   "false",
			},
			expect:          GitHubActions{},
			expectedIsDebug: true,
		},
		{
			name: "Gitea Actions - ACTIONS_STEP_DEBUG set to true",
			env: map[string]string{
				"GITEA_ACTIONS":      "true",
				"ACTIONS_STEP_DEBUG": "true",
			},
			expect:          GiteaActions{},
			expectedIsDebug: true,
		},
		{
			name: "Forgejo Actions - ACTIONS_STEP_DEBUG set to true",
			env: map[string]string{
				"FORGEJO_ACTIONS":    "true",
				"ACTIONS_STEP_DEBUG": "true",
			},
			expect:          ForgejoActions{},
			expectedIsDebug: true,
		},
		{
			name: "Jenkins",
			env: map[string]string{
				"JENKINS_URL": "http://example.com",
			},
			expect:          Jenkins{},
			expectedIsDebug: false,
		},
		{
			name: "GitLab CI",
			env: map[string]string{
				"GITLAB_CI": "http://example.com",
			},
			expect:          GitLabCi{},
			expectedIsDebug: false,
		},
		{
			name: "GitLab CI - CI_DEBUG_TRACE set to false",
			env: map[string]string{
				"GITLAB_CI":      "http://example.com",
				"CI_DEBUG_TRACE": "false",
			},
			expect:          GitLabCi{},
			expectedIsDebug: false,
		},
		{
			name: "GitLab CI - CI_DEBUG_TRACE set to true",
			env: map[string]string{
				"GITLAB_CI":      "http://example.com",
				"CI_DEBUG_TRACE": "true",
			},
			expect:          GitLabCi{},
			expectedIsDebug: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			got, gotErr := New()
			require.NoError(t, gotErr)
			assert.Equal(t, tt.expect, got)
			isDebug := got.IsDebug()
			assert.Equal(t, tt.expectedIsDebug, isDebug)
		})

	}
}
