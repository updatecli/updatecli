package github

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/shurcooL/githubv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

// tmpSuffix matches the unique part of the temporary branch name.
var tmpSuffix = regexp.MustCompile(`-updatecli-reset-\d+`)

// refRecordingClient serves branch lookups from refs and records every mutation.
type refRecordingClient struct {
	refs         map[string]string // qualified ref name -> head oid
	commitErr    error
	updateRefErr error
	ops          []string
}

func (c *refRecordingClient) Query(ctx context.Context, q interface{}, variables map[string]interface{}) error {
	rq, ok := q.(*refIDQuery)
	if !ok {
		c.fillHeadOid(q, variables)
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

// fillHeadOid answers queries that read the head of a branch through
// Repository.Ref.Target.Oid, like queryHeadOid. Other queries, such as the
// rate limit, are left empty.
func (c *refRecordingClient) fillHeadOid(q interface{}, variables map[string]interface{}) {
	name, ok := variables["qualifiedName"].(githubv4.String)
	if !ok {
		return
	}
	qualifiedName := string(name)
	if !strings.HasPrefix(qualifiedName, "refs/") {
		qualifiedName = "refs/heads/" + qualifiedName
	}
	oid, ok := c.refs[qualifiedName]
	if !ok {
		return
	}
	ref := reflect.ValueOf(q).Elem().FieldByName("Repository").FieldByName("Ref")
	if !ref.IsValid() || ref.Kind() != reflect.Ptr {
		return
	}
	ref.Set(reflect.New(ref.Type().Elem()))
	ref.Elem().FieldByName("Target").FieldByName("Oid").SetString(oid)
}

func (c *refRecordingClient) Mutate(ctx context.Context, m interface{}, input githubv4.Input, variables map[string]interface{}) error {
	before := len(c.ops)
	defer func() {
		for i := before; i < len(c.ops); i++ {
			c.ops[i] = tmpSuffix.ReplaceAllString(c.ops[i], "-updatecli-reset-N")
		}
	}()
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
		if c.updateRefErr != nil {
			return c.updateRefErr
		}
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
				"refs/heads/updatecli_42": "stale-oid",
			},
			wantOid: "new-oid",
			wantOps: []string{
				"createRef refs/heads/updatecli_42-updatecli-reset-N at main-oid",
				"commit on refs/heads/updatecli_42-updatecli-reset-N expecting main-oid",
				"updateRef id:refs/heads/updatecli_42 to new-oid force=true",
				"deleteRef id:refs/heads/updatecli_42-updatecli-reset-N",
			},
		},
		{
			name:    "missing working branch is created at the new commit",
			refs:    map[string]string{},
			wantOid: "new-oid",
			wantOps: []string{
				"createRef refs/heads/updatecli_42-updatecli-reset-N at main-oid",
				"commit on refs/heads/updatecli_42-updatecli-reset-N expecting main-oid",
				"createRef refs/heads/updatecli_42 at new-oid",
				"deleteRef id:refs/heads/updatecli_42-updatecli-reset-N",
			},
		},
		{
			name: "failed commit leaves the working branch alone",
			refs: map[string]string{
				"refs/heads/updatecli_42": "stale-oid",
			},
			commitErr: errors.New("boom"),
			wantErr:   true,
			wantOps: []string{
				"createRef refs/heads/updatecli_42-updatecli-reset-N at main-oid",
				"commit on refs/heads/updatecli_42-updatecli-reset-N expecting main-oid",
				"deleteRef id:refs/heads/updatecli_42-updatecli-reset-N",
			},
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

			oid, err := g.commitOnSourceBranch(context.Background(), "repo-id", "main-oid", "updatecli_42", "updatecli/updatecli", "bump", &githubv4.FileChanges{Additions: &additions})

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

func TestFastForwardWorkingBranch(t *testing.T) {
	tests := []struct {
		name         string
		refs         map[string]string
		updateRefErr error
		wantOid      string
		wantOps      []string
	}{
		{
			name: "working branch behind the local head is fast-forwarded",
			refs: map[string]string{
				"refs/heads/updatecli_42": "stale-oid",
			},
			wantOid: "local-oid",
			wantOps: []string{
				"updateRef id:refs/heads/updatecli_42 to local-oid force=false",
			},
		},
		{
			name: "refused fast-forward keeps the remote head",
			refs: map[string]string{
				"refs/heads/updatecli_42": "stale-oid",
			},
			updateRefErr: errors.New("Update is not a fast forward"),
			wantOid:      "stale-oid",
			wantOps: []string{
				"updateRef id:refs/heads/updatecli_42 to local-oid force=false",
			},
		},
		{
			name: "working branch moved since it was read is left alone",
			refs: map[string]string{
				"refs/heads/updatecli_42": "other-oid",
			},
			wantOid: "stale-oid",
		},
		{
			name:    "missing working branch is left alone",
			refs:    map[string]string{},
			wantOid: "stale-oid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &refRecordingClient{refs: tt.refs, updateRefErr: tt.updateRefErr}
			g := &Github{
				Spec:   Spec{Owner: "updatecli", Repository: "updatecli"},
				client: c,
			}

			oid := g.fastForwardWorkingBranch(context.Background(), "updatecli_42", "stale-oid", "local-oid")

			assert.Equal(t, tt.wantOid, oid)
			assert.Equal(t, tt.wantOps, c.ops)
		})
	}
}

// localGitHandler reports a local working branch at head with files changed,
// and no branch reset.
type localGitHandler struct {
	gitgeneric.GitHandler
	head  string
	files []string
}

func (h *localGitHandler) GetChangedFiles(workingDir string) ([]string, error) {
	return h.files, nil
}

func (h *localGitHandler) GetLatestCommitHash(workingDir string) (string, error) {
	return h.head, nil
}

func (h *localGitHandler) IsForceReset() bool {
	return false
}

func TestCreateCommitOnLocalHead(t *testing.T) {
	tests := []struct {
		name         string
		localHead    string
		updateRefErr error
		wantOps      []string
	}{
		{
			// The local working branch was fast-forwarded to the source
			// branch, the remote one is still at its stale head.
			name:      "remote working branch behind the local one",
			localHead: "main-oid",
			wantOps: []string{
				"updateRef id:refs/heads/updatecli_42 to main-oid force=false",
				"commit on refs/heads/updatecli_42 expecting main-oid",
			},
		},
		{
			name:      "remote working branch at the local head",
			localHead: "stale-oid",
			wantOps: []string{
				"commit on refs/heads/updatecli_42 expecting stale-oid",
			},
		},
		{
			name:         "fast-forward refused",
			localHead:    "main-oid",
			updateRefErr: errors.New("Update is not a fast forward"),
			wantOps: []string{
				"updateRef id:refs/heads/updatecli_42 to main-oid force=false",
				"commit on refs/heads/updatecli_42 expecting stale-oid",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "a.yaml"), []byte("tag: v2\n"), 0o600))

			c := &refRecordingClient{
				refs:         map[string]string{"refs/heads/updatecli_42": "stale-oid"},
				updateRefErr: tt.updateRefErr,
			}
			g := &Github{
				Spec:             Spec{Owner: "updatecli", Repository: "updatecli", Branch: "updatecli_42"},
				client:           c,
				nativeGitHandler: &localGitHandler{head: tt.localHead, files: []string{"a.yaml"}},
			}

			oid, err := g.CreateCommit(context.Background(), dir, "bump", 0)

			require.NoError(t, err)
			assert.Equal(t, "new-oid", oid)
			assert.Equal(t, tt.wantOps, c.ops)
		})
	}
}
