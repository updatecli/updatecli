package shell

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestShell_Target(t *testing.T) {
	tests := []struct {
		name              string
		command           string
		shell             string
		source            string
		dryrun            bool
		wantChanged       bool
		wantErr           bool
		wantCommandInMock string
		commandResult     commandResult
		commandEnv        []string
	}{
		{
			name:              "runs a target that does not change anything and no dryrun",
			command:           "do_not_change.sh",
			shell:             bashShell,
			source:            "1.2.3",
			wantChanged:       false,
			wantErr:           false,
			wantCommandInMock: bashShell + " " + wantedScriptFilename(t, "do_not_change.sh 1.2.3"),
			commandResult: commandResult{
				ExitCode: 0,
				Stdout:   "",
			},
			commandEnv: []string{"DRY_RUN=false"},
		},
		{
			name:              "runs a target that changes a value and no dryrun",
			command:           "change.sh",
			source:            "1.2.3",
			wantChanged:       true,
			wantErr:           false,
			wantCommandInMock: bashShell + " " + wantedScriptFilename(t, "change.sh 1.2.3"),
			commandResult: commandResult{
				ExitCode: 0,
				Stdout:   "1.2.3",
			},
			commandEnv: []string{"DRY_RUN=false"},
			shell:      "/bin/bash",
		},
		{
			name:              "runs a target with exit code 2 and no dryrun",
			command:           "change.sh",
			source:            "1.2.3",
			wantChanged:       false,
			wantErr:           true,
			wantCommandInMock: bashShell + " " + wantedScriptFilename(t, "change.sh 1.2.3"),
			commandResult: commandResult{
				ExitCode: 2,
				Stderr:   "Error: unable to change value to 1.2.3.",
			},
			commandEnv: []string{"DRY_RUN=false"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := MockCommandExecutor{
				Result: tt.commandResult,
			}
			s := Shell{
				executor: &mock,
				spec: Spec{
					Command: tt.command,
					Shell:   tt.shell,
				},
				interpreter: tt.shell,
			}

			// InitSuccess Criteria
			err := s.InitChangedIf()
			require.NoError(t, err)

			gotResult := result.Target{}

			err = s.Target(context.Background(), tt.source, nil, pathresolver.Resolver{}, tt.dryrun, &gotResult)

			if tt.wantErr {
				assert.Error(t, err)
				assert.False(t, gotResult.Changed)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantChanged, gotResult.Changed)

			assert.Equal(t, tt.wantCommandInMock, mock.GotCommand.Cmd)
			for _, wantEnv := range tt.commandEnv {
				assert.Contains(t, mock.GotCommand.Env, wantEnv)
			}
		})
	}
}

func TestShell_TargetFromSCM(t *testing.T) {
	tests := []struct {
		commandResult            commandResult
		wantFilesChanged         []string
		commandEnv               []string
		name                     string
		command                  string
		source                   string
		scmDir                   string
		mockReturnedChangedFiles []string
		wantMessage              string
		wantCommandInMock        string
		wantErr                  bool
		dryrun                   bool
		shell                    string
	}{
		{
			name:                     "runs a target that changes a value and no dryrun",
			command:                  "change.sh",
			source:                   "1.2.3",
			mockReturnedChangedFiles: []string{"pom.xml"},
			wantMessage:              `ran shell command "change.sh 1.2.3"`,
			wantErr:                  false,
			wantCommandInMock:        bashShell + " " + wantedScriptFilename(t, "change.sh 1.2.3"),
			commandResult: commandResult{
				ExitCode: 0,
				Stdout:   "Changed value from 1.2.2 to 1.2.3.",
			},
			wantFilesChanged: []string{"pom.xml"},
			commandEnv:       []string{"DRY_RUN=false"},
			shell:            bashShell,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := MockCommandExecutor{
				Result: tt.commandResult,
			}
			ms := scm.MockScm{
				WorkingDir:   tt.scmDir,
				ChangedFiles: tt.mockReturnedChangedFiles,
			}
			s := Shell{
				executor: &mock,
				spec: Spec{
					Command: tt.command,
					Shell:   tt.shell,
				},
				interpreter: tt.shell,
			}

			// InitSuccess Criteria
			err := s.InitChangedIf()
			require.NoError(t, err)

			gotResult := result.Target{}
			err = s.Target(context.Background(), tt.source, &ms, pathresolver.New(&ms, "", pathresolver.ManifestAssets{}), tt.dryrun, &gotResult)

			if tt.wantErr {
				assert.Error(t, err)
				assert.False(t, gotResult.Changed)
				return
			}

			require.NoError(t, err)

			assert.Equal(t, len(tt.wantFilesChanged) > 0, gotResult.Changed)
			assert.Equal(t, tt.wantFilesChanged, gotResult.Files)
			assert.Equal(t, tt.wantMessage, gotResult.Description)

			assert.Equal(t, tt.wantCommandInMock, mock.GotCommand.Cmd)
			for _, wantEnv := range tt.commandEnv {
				assert.Contains(t, mock.GotCommand.Env, wantEnv)
			}
		})
	}
}

// TestShell_TargetInformation covers the values a target reports as replaced and set: a
// command does not tell, so the spec does, as npm autodiscovery gives the version a lock
// file holds and the one it is updated to.
func TestShell_TargetInformation(t *testing.T) {
	tests := []struct {
		name               string
		source             string
		currentInformation string
		newInformation     string
		stdout             string
		dryRun             bool
		wantInformation    string
		wantNewInformation string
	}{
		{name: "changed, with both values", currentInformation: "1.21.0", newInformation: "1.22.0", stdout: "updated", wantInformation: "1.21.0", wantNewInformation: "1.22.0"},
		{name: "changed in dry run, with both values", dryRun: true, currentInformation: "1.21.0", newInformation: "1.22.0", stdout: "updated", wantInformation: "1.21.0", wantNewInformation: "1.22.0"},
		{name: "unchanged, already holds the new value", currentInformation: "1.21.0", newInformation: "1.22.0", wantInformation: "1.22.0", wantNewInformation: "1.22.0"},
		{name: "unchanged in dry run, with both values", dryRun: true, currentInformation: "1.21.0", newInformation: "1.22.0", wantInformation: "1.21.0", wantNewInformation: "1.21.0"},
		{name: "unchanged, already holds the source", source: "1.22.0", currentInformation: "1.21.0", wantInformation: "1.22.0", wantNewInformation: "1.22.0"},
		{name: "unchanged in dry run, with a source", dryRun: true, source: "1.22.0", currentInformation: "1.21.0", wantInformation: "1.21.0", wantNewInformation: "1.21.0"},
		{name: "unchanged in dry run, without a current value", dryRun: true, newInformation: "1.22.0"},
		{name: "unchanged, with a current value", currentInformation: "1.22.0", wantInformation: "1.22.0", wantNewInformation: "1.22.0"},
		{name: "changed, with a source", source: "1.22.0", currentInformation: "1.21.0", stdout: "updated", wantInformation: "1.21.0", wantNewInformation: "1.22.0"},
		{name: "changed, the new value takes precedence over the source", source: "v1.22.0", newInformation: "1.22.0", stdout: "updated", wantInformation: "unknown", wantNewInformation: "1.22.0"},
		{name: "unchanged, with a source only", source: "1.22.0", wantInformation: "1.22.0", wantNewInformation: "1.22.0"},
		{name: "changed, without any value", stdout: "updated", wantInformation: "unknown"},
		{name: "unchanged, without any value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Shell{
				executor: &MockCommandExecutor{Result: commandResult{Stdout: tt.stdout}},
				spec: Spec{
					Command:            "npm install",
					Shell:              bashShell,
					CurrentInformation: tt.currentInformation,
					NewInformation:     tt.newInformation,
				},
				interpreter: bashShell,
			}
			require.NoError(t, s.InitChangedIf())

			gotResult := result.Target{}
			require.NoError(t, s.Target(context.Background(), tt.source, nil, pathresolver.Resolver{}, tt.dryRun, &gotResult))

			assert.Equal(t, tt.stdout != "", gotResult.Changed)
			assert.Equal(t, tt.wantInformation, gotResult.Information)
			assert.Equal(t, tt.wantNewInformation, gotResult.NewInformation)
		})
	}
}
