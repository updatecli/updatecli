package pullrequest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	giteasdk "gitea.dev/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullRequestLabels(t *testing.T) {
	const repo = "/api/v1/repos/updatecli/project"
	pr := giteasdk.PullRequest{
		Index:  42,
		Head:   &giteasdk.PRBranchInfo{Name: "updatecli"},
		Base:   &giteasdk.PRBranchInfo{Name: "main"},
		Labels: []*giteasdk.Label{{ID: 1, Name: "triage"}},
	}
	var added [][]int64
	var editedLabel *giteasdk.Label
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case repo + "/labels":
			assert.Equal(t, http.MethodGet, r.Method)
			w.Header().Set("X-Total-Count", "3")
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(`[{"id":1,"name":"triage"},{"id":5,"name":"priority/high","exclusive":true}]`))
			} else {
				_, _ = w.Write([]byte(`[{"id":2,"name":"dependencies"}]`))
			}
		case "/api/v1/orgs/updatecli/labels":
			w.Header().Set("X-Total-Count", "2")
			_, _ = w.Write([]byte(`[{"id":3,"name":"dependencies"},{"id":4,"name":"go"}]`))
		case repo + "/pulls":
			_ = json.NewEncoder(w).Encode([]giteasdk.PullRequest{pr})
		case repo + "/pulls/42":
			var edit giteasdk.EditPullRequestOption
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&edit))
			assert.Nil(t, edit.Labels)
			if editedLabel != nil {
				pr.Labels = append(pr.Labels, editedLabel)
			}
			_ = json.NewEncoder(w).Encode(pr)
		case repo + "/issues/42/labels":
			assert.Equal(t, http.MethodPost, r.Method)
			var opt giteasdk.IssueLabelsOption
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&opt))
			added = append(added, opt.Labels)
			for _, id := range opt.Labels {
				pr.Labels = append(pr.Labels, &giteasdk.Label{ID: id})
			}
			_ = json.NewEncoder(w).Encode(pr.Labels)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := giteasdk.NewClient(server.URL)
	require.NoError(t, err)
	g := Gitea{
		client:       client,
		Owner:        "updatecli",
		Repository:   "project",
		SourceBranch: "updatecli",
		TargetBranch: "main",
		spec:         Spec{Labels: []string{"dependencies", "go", "go", "unknown"}, ForceLabelCreation: new(false)},
	}
	for range 2 {
		report := testActionReport("current")
		require.NoError(t, g.CreateAction(t.Context(), &report, false))
	}

	// A user added an exclusive label between listing and editing the pull request.
	editedLabel = &giteasdk.Label{ID: 6, Name: "priority/low", Exclusive: true}
	g.spec.Labels = []string{"priority/high"}
	report := testActionReport("current")
	require.ErrorContains(t, g.CreateAction(t.Context(), &report, false), `exclusive scope "priority"`)
	assert.Equal(t, [][]int64{{2, 4}}, added)
}

func TestPullRequestExclusiveLabels(t *testing.T) {
	low := &giteasdk.Label{ID: 1, Name: "priority/low", Exclusive: true}
	high := &giteasdk.Label{ID: 2, Name: "priority/high", Exclusive: true}
	both := []*giteasdk.Label{low, high}
	require.ErrorContains(t, checkExclusiveLabels(both, nil), `exclusive scope "priority"`)

	// Both labels were assigned before the scope became exclusive.
	require.ErrorContains(t, checkExclusiveLabels(both, both), `exclusive scope "priority"`)
}

func TestPullRequestLabelsChangedBetweenPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/repos/team/project/labels" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Total-Count", "2")
		// Renaming the first label moved it past "go" before the second page was read.
		if r.URL.Query().Get("page") == "1" {
			_, _ = w.Write([]byte(`[{"id":1,"name":"alpha"}]`))
		} else {
			_, _ = w.Write([]byte(`[{"id":1,"name":"zulu"}]`))
		}
	}))
	defer server.Close()

	client, err := giteasdk.NewClient(server.URL)
	require.NoError(t, err)
	g := Gitea{client: client, Owner: "team", Repository: "project", spec: Spec{Labels: []string{"go"}}}
	_, err = g.pullRequestLabels(t.Context(), nil)
	require.ErrorContains(t, err, "labels changed")
}

func TestPullRequestLabelCreation(t *testing.T) {
	var created []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/repos/team/project/labels", "GET /api/v1/repos/alice/project/labels":
			w.Header().Set("X-Total-Count", "1")
			_, _ = w.Write([]byte(`[{"id":1,"name":"old","is_archived":true}]`))
		case "GET /api/v1/orgs/team/labels", "GET /api/v1/orgs/alice/labels":
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case "GET /api/v1/repos/team/project/teams":
			_, _ = w.Write([]byte(`[]`))
		case "GET /api/v1/repos/alice/project/teams":
			http.Error(w, `{"message":"repo is not owned by an organization"}`, http.StatusMethodNotAllowed)
		case "POST /api/v1/repos/alice/project/labels":
			var opt giteasdk.CreateLabelOption
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&opt))
			created = append(created, opt.Name)
			if opt.Name == "denied" {
				http.Error(w, `{"message":"forbidden"}`, http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":2,"name":"go"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := giteasdk.NewClient(server.URL, giteasdk.SetGiteaVersion("1.24.0"))
	require.NoError(t, err)
	g := Gitea{
		client:     client,
		Owner:      "team",
		Repository: "project",
		spec:       Spec{Labels: []string{"old", "denied", "go", "go"}},
	}
	_, err = g.pullRequestLabels(t.Context(), nil)
	require.ErrorContains(t, err, "not found")

	g.Owner = "alice"
	labels, err := g.pullRequestLabels(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"denied", "go"}, created)
	assert.Equal(t, []*giteasdk.Label{{ID: 2, Name: "go"}}, labels)
}
