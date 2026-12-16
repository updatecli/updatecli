package pullrequest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/reports"
	"github.com/updatecli/updatecli/pkg/plugins/scms/tangled"
	"github.com/updatecli/updatecli/pkg/plugins/utils/action"
	api "tangled.org/core/api/org_tangled"
)

func TestIntroduction(t *testing.T) {
	report := reports.Action{PipelineTitle: "Update", ID: "pipeline"}.ToActionsMarkdownString()
	body, err := action.GeneratePullRequestBodyMarkdown("Reviewer notes\n\nAnother paragraph", report)
	require.NoError(t, err)
	intro, _ := splitReport(body)
	require.Equal(t, "Reviewer notes\n\nAnother paragraph", intro)
	intro, _ = splitReport(report)
	require.Empty(t, intro)
	intro, _ = splitReport("unstructured review text")
	require.Empty(t, intro)
}

func TestPullRequest(t *testing.T) {
	const did = "did:plc:project"
	const uri = "at://" + did + "/org.tangled.track.ticket/abc"
	var ticket *api.TrackTicket
	var patch *api.ReviewSubmitPatch_Patch
	var writes []string
	var failPatch, failRollback bool

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimPrefix(r.URL.Path, "/xrpc/")
		auth := r.Header.Get("Authorization")
		switch method {
		case "org.tangled.repo.getRepoByName":
			assert.Empty(t, auth)
			fmt.Fprintf(w, `{"uri":"at://%s/org.tangled.repo.manifest/self","knot":%q}`, did, r.Host)
		case "org.tangled.repo.listPulls":
			assert.Empty(t, auth)
			assert.Equal(t, "did:plc:bot", r.URL.Query().Get("author"))
			assert.Equal(t, did, r.URL.Query().Get("subject"))
			assert.Equal(t, "open", r.URL.Query().Get("status"))
			if ticket == nil {
				fmt.Fprint(w, `{"items":[]}`)
				return
			}
			record, err := json.Marshal(ticket)
			assert.NoError(t, err)
			fmt.Fprintf(w, `{"items":[
				{"uri":%q,"author":"did:plc:other","cid":"other","state":"open","value":%s},
				{"uri":%q,"author":"did:plc:bot","cid":"current","state":%q,"value":%s}
			]}`, uri+"-other", record, uri, *ticket.State, record)
		case "org.tangled.temp.review.listPatches":
			assert.Empty(t, auth)
			assert.Equal(t, uri, r.URL.Query().Get("ticket"))
			assert.Equal(t, "desc", r.URL.Query().Get("order"))
			if patch == nil {
				fmt.Fprint(w, `{"items":[]}`)
				return
			}
			fmt.Fprintf(w, `{"items":[{"value":{"$type":"org.tangled.review.patch","base":{"oid":%q},"head":{"oid":%q},"source":{"repo":%q,"branch":%q}}}]}`, patch.Base.Oid, patch.Head.Oid, did, *patch.SourceBranch)
		case "com.atproto.server.createSession":
			assert.Empty(t, auth)
			fmt.Fprint(w, `{"accessJwt":"session","did":"did:plc:bot"}`)
		case "com.atproto.server.getServiceAuth":
			assert.Equal(t, "Bearer session", auth)
			assert.Equal(t, did, r.URL.Query().Get("aud"))
			fmt.Fprintf(w, `{"token":%q}`, r.URL.Query().Get("lxm"))
		default:
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "Bearer "+method, auth)
			writes = append(writes, method)
			var body struct {
				Repo, Collection, Rkey, SwapRecord string
				Record                             *api.TrackTicket
				Patch                              *api.ReviewSubmitPatch_Patch
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, did, body.Repo)
			switch method {
			case "com.atproto.repo.createRecord", "com.atproto.repo.putRecord":
				assert.Equal(t, api.TrackTicketNSID, body.Collection)
				if method == "com.atproto.repo.putRecord" {
					assert.Equal(t, "abc", body.Rkey)
					assert.Equal(t, "current", body.SwapRecord)
				}
				ticket = body.Record
				assert.Equal(t, api.TrackTicketNSID, ticket.LexiconTypeID)
				assert.Equal(t, "main", *ticket.TargetBranch)
				fmt.Fprintf(w, `{"uri":%q,"cid":"current"}`, uri)
			case "org.tangled.review.submitPatch":
				if failPatch {
					http.Error(w, `{"error":"Rejected"}`, 400)
					return
				}
				patch = body.Patch
				assert.Equal(t, "abc", patch.Ticket)
				assert.Equal(t, did, patch.SourceRepo)
				assert.Equal(t, "updatecli_main_test", *patch.SourceBranch)
				fmt.Fprint(w, `{}`)
			case "com.atproto.repo.deleteRecord":
				if failRollback {
					http.Error(w, `{"error":"Rejected"}`, 400)
					return
				}
				assert.Equal(t, "abc", body.Rkey)
				assert.Equal(t, "current", body.SwapRecord)
				ticket = nil
				fmt.Fprint(w, `{}`)
			default:
				t.Errorf("unexpected write %q", method)
			}
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	g, err := tangled.New(map[string]any{"owner": "did:plc:owner", "repository": "project", "directory": dir, "apiurl": srv.URL}, "test")
	require.NoError(t, err)
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	defer r.Close()
	// Fixture commits use go-git directly and must work on hosts that sign by default.
	cfg, err := r.Config()
	require.NoError(t, err)
	cfg.Commit.GpgSign = config.OptBoolFalse
	require.NoError(t, r.SetConfig(cfg))
	_, err = r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{g.GetURL()}})
	require.NoError(t, err)
	w, err := r.Worktree()
	require.NoError(t, err)
	commit := func(msg string) plumbing.Hash {
		hash, err := w.Commit(msg, &git.CommitOptions{AllowEmptyCommits: true, Author: &object.Signature{Name: "Alice", Email: "a@example.com", When: time.Now()}})
		require.NoError(t, err)
		return hash
	}
	base := commit("base")
	target := plumbing.NewRemoteReferenceName("origin", "main")
	require.NoError(t, r.Storer.SetReference(plumbing.NewHashReference(target, base)))
	require.NoError(t, g.Checkout())
	push := func(version string) plumbing.Hash {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte(version), 0600))
		require.NoError(t, g.Add([]string{"version"}))
		require.NoError(t, g.Commit(t.Context(), version))
		ref, err := r.Head()
		require.NoError(t, err)
		remote := plumbing.NewRemoteReferenceName("origin", ref.Name().Short())
		require.NoError(t, r.Storer.SetReference(plumbing.NewHashReference(remote, ref.Hash())))
		return ref.Hash()
	}
	head := push("new version")
	a, err := New(Spec{Username: "did:plc:bot", Password: "app password", PDS: srv.URL, Body: "report"}, g)
	require.NoError(t, err)
	a.client.HTTP.Transport = srv.Client().Transport
	out := reports.Action{Title: "Update"}
	failPatch, failRollback = true, true
	require.ErrorContains(t, a.CreateAction(t.Context(), &out, false), "remove empty ticket")
	require.NotNil(t, ticket)
	require.Contains(t, ticket.Body.MarkupMarkdown.Text, sourceMarker(did, a.source))
	require.Equal(t, []string{"com.atproto.repo.createRecord", "org.tangled.review.submitPatch", "com.atproto.repo.deleteRecord"}, writes)
	failPatch, failRollback = false, false
	writes = nil
	// The failed initial round left a ticket with its source marker. A subsequent
	// publication reuses it instead of creating another ticket.
	require.NoError(t, a.CreateAction(t.Context(), &out, false))
	require.Equal(t, []string{"org.tangled.review.submitPatch"}, writes)
	require.Equal(t, "https://tangled.org/did:plc:owner/project/pulls/abc", out.Link)
	require.Equal(t, base.String(), patch.Base.Oid)
	require.Equal(t, head.String(), patch.Head.Oid)
	require.Equal(t, "open", *ticket.State)
	var found reports.Action
	require.NoError(t, a.CheckActionExist(t.Context(), &found))
	require.Equal(t, out.Link, found.Link)
	require.Equal(t, out.Title, found.Title)
	require.Equal(t, "report\n"+sourceMarker(did, a.source), found.Description)
	writes = nil
	require.NoError(t, a.CreateAction(t.Context(), &out, false))
	require.NoError(t, a.CleanAction(t.Context(), &out))
	require.Empty(t, writes)
	var unchanged reports.Action
	require.NoError(t, a.CheckActionExist(t.Context(), &unchanged))
	require.Equal(t, out.Link, unchanged.Link)
	require.Empty(t, writes)
	head = push("second update")
	out.Title = "New title"
	require.NoError(t, a.CreateAction(t.Context(), &out, false))
	require.Equal(t, []string{"com.atproto.repo.putRecord", "org.tangled.review.submitPatch"}, writes)
	require.Equal(t, head.String(), patch.Head.Oid)
	// Updating generated content retains reviewer prose before the report.
	a.spec.Body = ""
	previousReport := reports.Action{PipelineTitle: "Update", ID: "pipeline", Targets: []reports.ActionTarget{{ID: "old-target", Title: "Earlier target"}}}
	generated, err := action.GeneratePullRequestBodyMarkdown("Reviewer notes", previousReport.ToActionsMarkdownString())
	require.NoError(t, err)
	ticket.Body.MarkupMarkdown.Text = generated + "\n" + sourceMarker(did, a.source)
	writes = nil
	require.NoError(t, a.CreateAction(t.Context(), &reports.Action{PipelineTitle: "Updated", ID: "pipeline"}, false))
	require.Equal(t, []string{"com.atproto.repo.putRecord"}, writes)
	require.Contains(t, ticket.Body.MarkupMarkdown.Text, "Reviewer notes")
	require.Contains(t, ticket.Body.MarkupMarkdown.Text, "Earlier target")
	require.Contains(t, ticket.Body.MarkupMarkdown.Text, "# Updated\n\nPipeline ID:")
	require.Contains(t, ticket.Body.MarkupMarkdown.Text, sourceMarker(did, a.source))
	a.spec.Body = "report"
	// Retry a failed round through the normal publication path.
	writes = nil
	head = push("third update")
	failPatch = true
	require.ErrorContains(t, a.CreateAction(t.Context(), &reports.Action{Title: "New title"}, false), "submit Tangled patch")
	failPatch = false
	writes = nil
	require.NoError(t, a.CreateAction(t.Context(), &reports.Action{Title: "New title"}, false))
	require.Equal(t, []string{"org.tangled.review.submitPatch"}, writes)
	require.Equal(t, head.String(), patch.Head.Oid)
	writes = nil
	// A closed pull is not an open match; a later publication can create a new one.
	ticket.State = new("closed")
	var closed reports.Action
	require.NoError(t, a.CheckActionExist(t.Context(), &closed))
	require.Empty(t, closed.Link)
	require.NoError(t, a.CreateAction(t.Context(), &reports.Action{Title: "Retry"}, false))
	require.Equal(t, []string{"com.atproto.repo.createRecord", "org.tangled.review.submitPatch"}, writes)
	writes = nil
	ticket.State = new("open")
	require.NoError(t, r.Storer.SetReference(plumbing.NewHashReference(target, head)))
	checks := 0
	require.NoError(t, a.cleanAction(t.Context(), &out, func() (bool, error) { checks++; return checks == 1, nil }))
	require.Equal(t, 2, checks)
	require.Equal(t, "open", *ticket.State)
	require.Empty(t, writes)
	require.NoError(t, a.cleanAction(t.Context(), &out, func() (bool, error) { return true, nil }))
	require.Equal(t, "closed", *ticket.State)
	require.Empty(t, out.Link)
}
