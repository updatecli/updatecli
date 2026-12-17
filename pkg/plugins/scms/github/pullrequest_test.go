package github

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/shurcooL/githubv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/reports"
	"github.com/updatecli/updatecli/pkg/plugins/scms/github/client"
)

/*
mockPullRequestClient answers the queries used to look up and clean a pull request:
  - the parent of a fork
  - the head commit of the working branch
  - the pull request associated to the working branch

The branch and pull request answers can change between calls as the GitHub API
catches up with what Updatecli just pushed.
*/
type mockPullRequestClient struct {
	queries              int
	queryErr             error
	pullRequestVariables map[string]interface{}

	// remoteBranchHeadOids contains the head commit returned for each query
	remoteBranchHeadOids []string
	// pullRequests contains the pull request returned for each query.
	// An empty ID means that no open pull request exists.
	pullRequests []PullRequestApi

	remoteBranchHeadOidCounter int
	pullRequestCounter         int
}

func (m *mockPullRequestClient) Query(ctx context.Context, q interface{}, variables map[string]interface{}) error {
	m.queries++
	if m.queryErr != nil {
		return m.queryErr
	}

	query := reflect.ValueOf(q).Elem()

	repository := query.FieldByName("Repository")
	// Only the rate limit is queried
	if !repository.IsValid() {
		return nil
	}

	if repository.FieldByName("Parent").IsValid() {
		return json.Unmarshal([]byte(`{"repository": {
			"owner": {"login": "user"}, "name": "fork",
			"parent": {"owner": {"login": "upstream"}, "name": "project"}
		}}`), q)
	}

	if pullRequests := repository.FieldByName("PullRequests"); pullRequests.IsValid() {
		m.pullRequestVariables = variables
		pullRequest := next(m.pullRequests, &m.pullRequestCounter)

		nodes := []PullRequestApi{pullRequest}
		if pullRequest.ID == "" {
			nodes = []PullRequestApi{}
		}

		pullRequests.FieldByName("Nodes").Set(reflect.ValueOf(nodes))

		return nil
	}

	// Otherwise this is the query looking for the head commit of a branch
	defaultBranchRef := repository.FieldByName("DefaultBranchRef")
	defaultBranchRef.Set(reflect.New(defaultBranchRef.Type().Elem()))
	defaultBranchRef.Elem().FieldByName("Target").FieldByName("Oid").SetString("defaultBranchOid")

	headOid := next(m.remoteBranchHeadOids, &m.remoteBranchHeadOidCounter)
	// An empty head commit means that the branch doesn't exist
	if headOid == "" {
		return nil
	}

	ref := repository.FieldByName("Ref")
	ref.Set(reflect.New(ref.Type().Elem()))
	ref.Elem().FieldByName("Target").FieldByName("Oid").SetString(headOid)

	return nil
}

func (m *mockPullRequestClient) Mutate(ctx context.Context, mutation interface{}, input githubv4.Input, variables map[string]interface{}) error {
	return nil
}

// next returns the value matching the current counter, or the last one once the list is
// exhausted, then increments the counter.
func next[T any](values []T, counter *int) T {
	var value T

	if len(values) == 0 {
		return value
	}

	if *counter < len(values) {
		value = values[*counter]
	} else {
		value = values[len(values)-1]
	}

	*counter++

	return value
}

func newTestPullRequest(c client.Client, remotePullRequest PullRequestApi) PullRequest {
	return PullRequest{
		gh: &Github{
			Spec: Spec{
				Owner:      "updatecli",
				Repository: "updatecli",
				Branch:     "main",
			},
			client: c,
		},
		repository: &Repository{
			Owner: "updatecli",
			Name:  "updatecli",
		},
		remotePullRequest: remotePullRequest,
	}
}

func TestCheckActionExist(t *testing.T) {
	spec := Spec{Owner: "user", Repository: "fork", Branch: "main"}

	t.Run("look up the pull request directly", func(t *testing.T) {
		existing := PullRequestApi{
			ID:   "pr-id",
			Url:  "https://github.com/user/fork/pull/1",
			Body: "Update dependencies",
		}
		t.Cleanup(func() { delete(AnnouncedExistingPullRequest, existing.ID) })

		c := &mockPullRequestClient{pullRequests: []PullRequestApi{existing}}
		pr, err := NewAction(ActionSpec{}, &Github{Spec: spec, client: c})
		require.NoError(t, err)

		var report reports.Action
		require.NoError(t, pr.CheckActionExist(t.Context(), &report))
		assert.Equal(t, existing.Url, report.Link)
		assert.Equal(t, 1, c.queries)
		assert.Equal(t, githubv4.String("user"), c.pullRequestVariables[keyOwner])
		assert.Equal(t, githubv4.String("fork"), c.pullRequestVariables[keyName])
	})

	t.Run("look up the pull request on the parent", func(t *testing.T) {
		c := &mockPullRequestClient{}
		pr, err := NewAction(ActionSpec{Parent: true}, &Github{Spec: spec, client: c})
		require.NoError(t, err)
		require.NoError(t, pr.CheckActionExist(t.Context(), &reports.Action{}))

		assert.Equal(t, githubv4.String("upstream"), c.pullRequestVariables[keyOwner])
		assert.Equal(t, githubv4.String("project"), c.pullRequestVariables[keyName])
	})

	t.Run("retry the pull request without querying the rate limit separately", func(t *testing.T) {
		c := &mockPullRequestClient{queryErr: errors.New("You have exceeded a secondary rate limit.")}
		pr, err := NewAction(ActionSpec{}, &Github{Spec: spec, client: c})
		require.NoError(t, err)

		err = pr.CheckActionExist(t.Context(), &reports.Action{})
		require.ErrorContains(t, err, ErrAPIRateLimitExceededFinalAttempt)
		assert.Equal(t, client.MaxRetry+1, c.queries)
	})
}

func TestIsPullRequestEmpty(t *testing.T) {
	testdata := []struct {
		name                 string
		remotePullRequest    PullRequestApi
		remoteBranchHeadOids []string
		pullRequests         []PullRequestApi
		expectedResult       bool
		expectedSleeps       int
	}{
		{
			name: "pull request up to date with the working branch and without any changed file",
			remotePullRequest: PullRequestApi{
				ID:           "prid",
				HeadRefOid:   "commitA",
				ChangedFiles: 0,
			},
			remoteBranchHeadOids: []string{"commitA"},
			expectedResult:       true,
		},
		{
			name: "pull request up to date with the working branch and with changed files",
			remotePullRequest: PullRequestApi{
				ID:           "prid",
				HeadRefOid:   "commitA",
				ChangedFiles: 2,
			},
			remoteBranchHeadOids: []string{"commitA"},
			expectedResult:       false,
		},
		{
			/*
				GitHub didn't process yet the commit that Updatecli just pushed so the
				pull request temporarily reports no changed file.
				Once the pull request state caught up, it does contain a changed file
				so it must not be closed.
			*/
			name: "pull request state is stale then catch up with the working branch",
			remotePullRequest: PullRequestApi{
				ID:           "prid",
				HeadRefOid:   "commitA",
				ChangedFiles: 0,
			},
			remoteBranchHeadOids: []string{"commitB"},
			pullRequests: []PullRequestApi{
				{
					ID:           "prid",
					HeadRefOid:   "commitB",
					ChangedFiles: 1,
				},
			},
			expectedResult: false,
			expectedSleeps: 1,
		},
		{
			name: "pull request state never catches up with the working branch",
			remotePullRequest: PullRequestApi{
				ID:           "prid",
				HeadRefOid:   "commitA",
				ChangedFiles: 0,
			},
			remoteBranchHeadOids: []string{"commitB"},
			pullRequests: []PullRequestApi{
				{
					ID:           "prid",
					HeadRefOid:   "commitA",
					ChangedFiles: 0,
				},
			},
			expectedResult: false,
			expectedSleeps: 2,
		},
		{
			name: "working branch doesn't exist anymore",
			remotePullRequest: PullRequestApi{
				ID:           "prid",
				HeadRefOid:   "commitA",
				ChangedFiles: 0,
			},
			remoteBranchHeadOids: []string{""},
			pullRequests: []PullRequestApi{
				{
					ID:           "prid",
					HeadRefOid:   "commitA",
					ChangedFiles: 0,
				},
			},
			expectedResult: false,
			expectedSleeps: 2,
		},
		{
			name: "pull request isn't open anymore",
			remotePullRequest: PullRequestApi{
				ID:           "prid",
				HeadRefOid:   "commitA",
				ChangedFiles: 0,
			},
			remoteBranchHeadOids: []string{"commitB"},
			pullRequests:         []PullRequestApi{{}},
			expectedResult:       false,
			expectedSleeps:       1,
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			sleeps := 0
			defaultCleanupSleep := cleanupSleep
			cleanupSleep = func(d time.Duration) { sleeps++ }
			defer func() { cleanupSleep = defaultCleanupSleep }()

			mockClient := mockPullRequestClient{
				remoteBranchHeadOids: tt.remoteBranchHeadOids,
				pullRequests:         tt.pullRequests,
			}

			pullRequest := newTestPullRequest(&mockClient, tt.remotePullRequest)

			gotResult, gotErr := pullRequest.isPullRequestEmpty(context.Background(), cleanupMaxAttempts)

			require.NoError(t, gotErr)
			assert.Equal(t, tt.expectedResult, gotResult)
			assert.Equal(t, tt.expectedSleeps, sleeps)
		})
	}
}
