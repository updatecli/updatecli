package compose

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/lithammer/dedent"
	validator "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeComposeFiles writes each file, indented for readability, under a new directory and
// returns that directory.
func writeComposeFiles(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(dedent.Dedent(content)), 0o600))
	}

	return dir
}

func TestValidate(t *testing.T) {

	testCases := []struct {
		name  string
		files map[string]string
		// expected lists each problem as "<file> <path> <warning>: <message>", with the
		// file relative to the test directory.
		expected  []string
		fileCount int
	}{
		{
			name: "a valid compose file with an include",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					values:
					  - values.yaml
					include:
					  - compose.d/other.yaml
					policies:
					  - id: local
					    config:
					      - updatecli.d/
					`,
				"values.yaml":            "scm: {}\n",
				"updatecli.d/local.yaml": "name: local\n",
				"compose.d/other.yaml": `
					name: other
					policies:
					  - policy: ghcr.io/updatecli/policies/example:0.1.0
					    values:
					      - ../values.yaml
					`,
			},
			fileCount: 2,
		},
		{
			name: "an unknown key",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					polices:
					  - config: [updatecli.d/]
					`,
			},
			expected:  []string{`updatecli-compose.yaml  false: unknown key "polices"`},
			fileCount: 1,
		},
		{
			name: "files that do not exist",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					env_files:
					  - .env
					include:
					  - missing.yaml
					policies:
					  - config:
					      - updatecli.d/
					    values:
					      - values.yaml
					`,
			},
			expected: []string{
				`updatecli-compose.yaml env_files.0 false: ".env" does not exist`,
				`updatecli-compose.yaml policies.0.config.0 false: "updatecli.d/" does not exist`,
				`updatecli-compose.yaml policies.0.values.0 false: "values.yaml" does not exist`,
				`updatecli-compose.yaml include.0 false: reading "missing.yaml"`,
			},
			fileCount: 1,
		},
		{
			name: "a policy naming no manifest, and an empty one",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					policies:
					  - name: values only
					    values:
					      - values.yaml
					  - name: empty
					`,
				"values.yaml": "scm: {}\n",
			},
			expected: []string{
				`updatecli-compose.yaml policies.0 true: neither "policy" nor "config": Updatecli runs "updatecli.yaml" or "updatecli.d" from the working directory`,
				`updatecli-compose.yaml policies.1 true: empty policy, Updatecli skips it`,
			},
			fileCount: 1,
		},
		{
			name: "a missing name",
			files: map[string]string{
				"updatecli-compose.yaml": `
					policies:
					  - config: [updatecli.d/]
					`,
				"updatecli.d/local.yaml": "name: local\n",
			},
			expected:  []string{`updatecli-compose.yaml  true: missing required key(s) "name"`},
			fileCount: 1,
		},
		{
			name: "an empty included file",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					include:
					  - empty.yaml
					`,
				"empty.yaml": "# nothing yet\n",
			},
			fileCount: 2,
		},
		{
			name: "a wrong type does not hide the included files",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					policies:
					  id: x
					include:
					  - team.yaml
					`,
				"team.yaml": `
					name: team
					polices: []
					`,
			},
			expected: []string{
				`updatecli-compose.yaml policies false: expected array, got object`,
				`team.yaml  false: unknown key "polices"`,
			},
			fileCount: 2,
		},
		{
			name: "a policy id used twice across includes",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					include:
					  - other.yaml
					policies:
					  - id: golang
					    policy: ghcr.io/updatecli/policies/golang:0.1.0
					`,
				"other.yaml": `
					name: other
					policies:
					  - id: golang
					    policy: ghcr.io/updatecli/policies/golang/major:0.1.0
					`,
			},
			expected:  []string{`other.yaml policies.0.id true: policy id "golang" is already used by`},
			fileCount: 2,
		},
		{
			name: "an include cycle, and a file included twice",
			files: map[string]string{
				"updatecli-compose.yaml": `
					name: root
					include:
					  - a.yaml
					  - b.yaml
					`,
				"a.yaml": `
					name: a
					include:
					  - b.yaml
					`,
				"b.yaml": `
					name: b
					include:
					  - updatecli-compose.yaml
					`,
			},
			expected:  []string{`b.yaml include.0 true: "updatecli-compose.yaml" is already being included`},
			fileCount: 3,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			dir := writeComposeFiles(t, testCase.files)

			problems, fileCount, err := Validate(filepath.Join(dir, "updatecli-compose.yaml"))
			require.NoError(t, err)
			assert.Equal(t, testCase.fileCount, fileCount)

			got := make([]string, len(problems))
			for i, problem := range problems {
				file, err := filepath.Rel(dir, problem.File)
				require.NoError(t, err)
				got[i] = file + " " + problem.Path + " " + strconv.FormatBool(problem.Warning) + ": " + problem.Message
			}

			require.Lenf(t, got, len(testCase.expected), "unexpected problem(s): %q", got)
			for i := range testCase.expected {
				assert.Contains(t, got[i], testCase.expected[i])
			}
		})
	}
}

func TestValidate_MissingComposeFile(t *testing.T) {
	_, _, err := Validate(filepath.Join(t.TempDir(), "updatecli-compose.yaml"))
	require.ErrorContains(t, err, "reading Updatecli compose file")
}

func TestValidate_SchemaUnavailable(t *testing.T) {
	original := getComposeSchema
	t.Cleanup(func() { getComposeSchema = original })
	getComposeSchema = func() (*validator.Schema, error) { return nil, errors.New("broken schema") }

	dir := writeComposeFiles(t, map[string]string{"updatecli-compose.yaml": "name: root\n"})

	problems, _, err := Validate(filepath.Join(dir, "updatecli-compose.yaml"))
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.False(t, problems[0].Warning)
	assert.Contains(t, problems[0].Message, "broken schema")
}

// TestValidate_UncheckableFile checks that a file Updatecli cannot inspect is an error that
// says why, not reported as missing.
func TestValidate_UncheckableFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a directory the current user cannot search")
	}

	dir := writeComposeFiles(t, map[string]string{
		"updatecli-compose.yaml": "name: root\nvalues:\n  - locked/values.yaml\n",
		"locked/values.yaml":     "a: b\n",
	})
	locked := filepath.Join(dir, "locked")
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	problems, _, err := Validate(filepath.Join(dir, "updatecli-compose.yaml"))
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.False(t, problems[0].Warning)
	assert.Equal(t, "values.0", problems[0].Path)
	assert.Contains(t, problems[0].Message, `checking "locked/values.yaml"`)
	assert.Contains(t, problems[0].Message, "permission denied")
}

// TestGetPolicies_PartialFailure checks that a policy that cannot be loaded does not hide
// the others, which compose validate still checks.
func TestGetPolicies_PartialFailure(t *testing.T) {
	dir := writeComposeFiles(t, map[string]string{
		"updatecli-compose.yaml": `
			name: root
			policies:
			  - policy: "not a valid reference"
			  - config:
			      - updatecli.d/
			`,
		"updatecli.d/local.yaml": "name: local\n",
	})

	composeFiles, err := New(filepath.Join(dir, "updatecli-compose.yaml"), map[string]bool{})
	require.NoError(t, err)
	require.Len(t, composeFiles, 1)

	manifests, err := composeFiles[0].GetPolicies(false, nil, nil)
	require.ErrorContains(t, err, "not a valid reference")
	require.Len(t, manifests, 1)
	assert.Equal(t, []string{filepath.Join(dir, "updatecli.d")}, manifests[0].Manifests)
}
