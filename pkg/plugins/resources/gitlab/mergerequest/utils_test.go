package mergerequest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsRemoteBranchExist(t *testing.T) {

	testdata := []struct {
		name           string
		spec           Spec
		expectedResult bool
	}{
		{
			name: "Existing branch",
			spec: Spec{
				Owner:        "olblak",
				Repository:   "updatecli",
				SourceBranch: "main",
				TargetBranch: "main",
			},
			expectedResult: true,
		},
		{
			name: "Existing branch",
			spec: Spec{
				Owner:        "olblak",
				Repository:   "updatecli",
				SourceBranch: "donotexist",
				TargetBranch: "donotexist",
			},
			expectedResult: false,
		},
	}

	for _, td := range testdata {
		t.Run(td.name, func(t *testing.T) {
			gitlab, err := New(td.spec, nil)
			if err != nil {
				t.Fatalf("failed to create Gitlab instance: %v", err)
			}

			gotResult, err := gitlab.isRemoteBranchesExist()
			require.NoError(t, err)

			require.Equal(t, td.expectedResult, gotResult)

		})
	}
}

// TestIsRemoteBranchesExistStaleList checks that a branch just pushed is found
// even though GitLab still serves the list of branches it cached before the push.
func TestIsRemoteBranchesExistStaleList(t *testing.T) {
	const branchesPath = "/api/v4/projects/updatecli/updatecli/repository/branches"

	testdata := []struct {
		name           string
		sourceBranch   string
		targetBranch   string
		expectedResult bool
		wantErr        bool
	}{
		{
			name:           "Source branch just pushed",
			sourceBranch:   "updatecli_main_1234",
			targetBranch:   "main",
			expectedResult: true,
		},
		{
			name:           "Branch name with a slash",
			sourceBranch:   "updatecli_main_1234",
			targetBranch:   "env/test",
			expectedResult: true,
		},
		{
			name:         "Source branch missing",
			sourceBranch: "missing",
			targetBranch: "main",
		},
		{
			name:         "Target branch missing",
			sourceBranch: "updatecli_main_1234",
			targetBranch: "missing",
		},
		{
			name:         "Access denied",
			sourceBranch: "forbidden",
			targetBranch: "main",
			wantErr:      true,
		},
	}

	for _, td := range testdata {
		t.Run(td.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")

				switch r.URL.Path {
				case branchesPath:
					w.Header().Set("X-Total-Pages", "1")
					fmt.Fprint(w, `[{"name":"env/test"},{"name":"main"}]`)
				case branchesPath + "/main", branchesPath + "/env/test", branchesPath + "/updatecli_main_1234":
					fmt.Fprint(w, `{}`)
				case branchesPath + "/forbidden":
					w.WriteHeader(http.StatusForbidden)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			gitlab, err := New(map[string]any{
				"url":          server.URL,
				"owner":        "updatecli",
				"repository":   "updatecli",
				"sourcebranch": td.sourceBranch,
				"targetbranch": td.targetBranch,
			}, nil)
			require.NoError(t, err)

			gotResult, err := gitlab.isRemoteBranchesExist()
			if td.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, td.expectedResult, gotResult)
		})
	}
}

func TestFindExistingMR_Table(t *testing.T) {
	testdata := []struct {
		name string
		spec Spec
	}{
		{
			name: "NoMergeRequest",
			spec: Spec{
				Owner:        "olblak",
				Repository:   "updatecli",
				SourceBranch: "donotexist",
				TargetBranch: "donotexist",
			},
		},
		{
			name: "NoOpenedMergeRequestBetweenMainBranches",
			spec: Spec{
				Owner:        "olblak",
				Repository:   "updatecli",
				SourceBranch: "main",
				TargetBranch: "main",
			},
		},
	}

	for _, td := range testdata {
		tc := td
		t.Run(tc.name, func(t *testing.T) {
			gitlab, err := New(tc.spec, nil)
			if err != nil {
				t.Fatalf("failed to create Gitlab instance: %v", err)
			}

			mr, err := gitlab.findExistingMR()
			require.NoError(t, err)
			require.Nil(t, mr)
		})
	}
}
