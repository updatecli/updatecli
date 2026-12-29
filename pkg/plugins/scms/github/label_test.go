package github

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/shurcooL/githubv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// labelCreatingClient records the createLabel mutations it receives
// and answers them with the created label, or with err when set.
type labelCreatingClient struct {
	inputs []githubv4.CreateLabelInput
	err    error
}

func (c *labelCreatingClient) Query(ctx context.Context, q interface{}, variables map[string]interface{}) error {
	return nil
}

func (c *labelCreatingClient) Mutate(ctx context.Context, m interface{}, input githubv4.Input, variables map[string]interface{}) error {
	in, ok := input.(githubv4.CreateLabelInput)
	if !ok {
		return errors.New("unexpected mutation input")
	}
	c.inputs = append(c.inputs, in)
	if c.err != nil {
		return c.err
	}

	label := reflect.ValueOf(m).Elem().FieldByName("CreateLabel").FieldByName("Label")
	label.FieldByName("ID").SetString("label-id")
	label.FieldByName("Name").SetString(string(in.Name))
	label.FieldByName("Description").SetString(string(*in.Description))

	return nil
}

func TestCreateLabel(t *testing.T) {
	t.Run("label is created with the Updatecli color and description", func(t *testing.T) {
		c := &labelCreatingClient{}
		g := &Github{client: c}

		label, err := g.createLabel(context.Background(), "repo-id", "dependencies", 0)
		require.NoError(t, err)

		assert.Equal(t, repositoryLabelApi{
			ID:          "label-id",
			Name:        "dependencies",
			Description: createdLabelDescription,
		}, label)

		require.Len(t, c.inputs, 1)
		assert.Equal(t, githubv4.ID("repo-id"), c.inputs[0].RepositoryID)
		assert.Equal(t, githubv4.String("dependencies"), c.inputs[0].Name)
		assert.Equal(t, githubv4.String(createdLabelColor), c.inputs[0].Color)
	})

	t.Run("an error other than the rate limit is returned without retry", func(t *testing.T) {
		c := &labelCreatingClient{err: errors.New("Resource not accessible by integration")}
		g := &Github{client: c}

		_, err := g.createLabel(context.Background(), "repo-id", "dependencies", 0)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `creating label "dependencies"`)
		assert.Len(t, c.inputs, 1)
	})
}

func TestMatchLabels(t *testing.T) {
	repositoryLabels := []repositoryLabelApi{
		{ID: "1", Name: "bug", Description: "Something isn't working"},
		{ID: "2", Name: "enhancement", Description: "New feature or request"},
	}

	tests := []struct {
		name        string
		wanted      []string
		wantMatched []repositoryLabelApi
		wantMissing []string
	}{
		{
			name:        "all labels already exist",
			wanted:      []string{"bug", "enhancement"},
			wantMatched: []repositoryLabelApi{repositoryLabels[0], repositoryLabels[1]},
			wantMissing: nil,
		},
		{
			name:        "some labels are missing",
			wanted:      []string{"bug", "updatecli"},
			wantMatched: []repositoryLabelApi{repositoryLabels[0]},
			wantMissing: []string{"updatecli"},
		},
		{
			name:        "no labels wanted",
			wanted:      nil,
			wantMatched: nil,
			wantMissing: nil,
		},
		{
			name:        "none of the wanted labels exist",
			wanted:      []string{"updatecli", "ci"},
			wantMatched: nil,
			wantMissing: []string{"updatecli", "ci"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matched, missing := matchLabels(tt.wanted, repositoryLabels)
			assert.Equal(t, tt.wantMatched, matched)
			assert.Equal(t, tt.wantMissing, missing)
		})
	}
}

func TestLabelRepository(t *testing.T) {
	repository := &Repository{
		ID:          "fork-id",
		Owner:       "olblak",
		Name:        "updatecli",
		ParentID:    "parent-id",
		ParentOwner: "updatecli",
		ParentName:  "updatecli",
	}

	t.Run("the current repository owns the pull request", func(t *testing.T) {
		p := PullRequest{repository: repository}
		id, owner, name := p.labelRepository()
		assert.Equal(t, []string{"fork-id", "olblak", "updatecli"}, []string{id, owner, name})
	})

	t.Run("the parent repository owns the pull request", func(t *testing.T) {
		p := PullRequest{repository: repository, spec: ActionSpec{Parent: true}}
		id, owner, name := p.labelRepository()
		assert.Equal(t, []string{"parent-id", "updatecli", "updatecli"}, []string{id, owner, name})
	})
}
