package github

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/shurcooL/githubv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refRecordingClient serves branch lookups from refs and records every mutation.
type refRecordingClient struct {
	refs      map[string]string // qualified ref name -> head oid
	commitErr error
	ops       []string
}

func (c *refRecordingClient) Query(ctx context.Context, q interface{}, variables map[string]interface{}) error {
	rq, ok := q.(*refIDQuery)
	if !ok {
		// Rate limit queries and the like.
		return nil
	}
	rq.Repository.ID = "repo-id"
	name := string(variables["qualifiedName"].(githubv4.String))
	if oid, ok := c.refs[name]; ok {
		rq.Repository.Ref = &struct {
			ID     string
			Target struct {
				Oid string
			}
		}{ID: "id:" + name}
		rq.Repository.Ref.Target.Oid = oid
	}
	return nil
}

func (c *refRecordingClient) Mutate(ctx context.Context, m interface{}, input githubv4.Input, variables map[string]interface{}) error {
	switch in := input.(type) {
	case githubv4.CreateRefInput:
		c.ops = append(c.ops, fmt.Sprintf("createRef %s at %s", in.Name, in.Oid))
		if cr, ok := m.(*createRefMutation); ok {
			cr.CreateRef.Ref.ID = "id:" + string(in.Name)
		}
	case githubv4.CreateCommitOnBranchInput:
		c.ops = append(c.ops, fmt.Sprintf("commit on %s expecting %s", *in.Branch.BranchName, in.ExpectedHeadOid))
		if c.commitErr != nil {
			return c.commitErr
		}
		m.(*commitQuery).CreateCommitOnBranch.Commit.OID = "new-oid"
	case githubv4.UpdateRefInput:
		c.ops = append(c.ops, fmt.Sprintf("updateRef %v to %s force=%v", in.RefID, in.Oid, *in.Force))
	case githubv4.DeleteRefInput:
		c.ops = append(c.ops, fmt.Sprintf("deleteRef %v", in.RefID))
	default:
		return fmt.Errorf("unexpected mutation input %T", input)
	}
	return nil
}

func TestCommitOnSourceBranch(t *testing.T) {
	tests := []struct {
		name      string
		refs      map[string]string
		commitErr error
		wantOid   string
		wantErr   bool
		wantOps   []string
	}{
		{
			name: "existing working branch is moved to the new commit",
			refs: map[string]string{
				"refs/heads/main":         "main-oid",
				"refs/heads/updatecli_42": "stale-oid",
			},
			wantOid: "new-oid",
			wantOps: []string{
				"createRef refs/heads/updatecli_42-updatecli-reset at main-oid",
				"commit on refs/heads/updatecli_42-updatecli-reset expecting main-oid",
				"updateRef id:refs/heads/updatecli_42 to new-oid force=true",
				"deleteRef id:refs/heads/updatecli_42-updatecli-reset",
			},
		},
		{
			name: "missing working branch is created at the new commit",
			refs: map[string]string{
				"refs/heads/main": "main-oid",
			},
			wantOid: "new-oid",
			wantOps: []string{
				"createRef refs/heads/updatecli_42-updatecli-reset at main-oid",
				"commit on refs/heads/updatecli_42-updatecli-reset expecting main-oid",
				"createRef refs/heads/updatecli_42 at new-oid",
				"deleteRef id:refs/heads/updatecli_42-updatecli-reset",
			},
		},
		{
			name: "failed commit leaves the working branch alone",
			refs: map[string]string{
				"refs/heads/main":         "main-oid",
				"refs/heads/updatecli_42": "stale-oid",
			},
			commitErr: errors.New("boom"),
			wantErr:   true,
			wantOps: []string{
				"createRef refs/heads/updatecli_42-updatecli-reset at main-oid",
				"commit on refs/heads/updatecli_42-updatecli-reset expecting main-oid",
				"deleteRef id:refs/heads/updatecli_42-updatecli-reset",
			},
		},
		{
			name:    "missing source branch",
			refs:    map[string]string{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &refRecordingClient{refs: tt.refs, commitErr: tt.commitErr}
			g := &Github{
				Spec:   Spec{Owner: "updatecli", Repository: "updatecli"},
				client: c,
			}
			additions := []githubv4.FileAddition{{Path: "a.yaml", Contents: base64Content("tag: v2\n")}}

			oid, err := g.commitOnSourceBranch(context.Background(), "main", "updatecli_42", "updatecli/updatecli", "bump", &githubv4.FileChanges{Additions: &additions})

			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantOid, oid)
			assert.Equal(t, tt.wantOps, c.ops)
		})
	}
}
