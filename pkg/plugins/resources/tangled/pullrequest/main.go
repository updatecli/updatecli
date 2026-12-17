// Package pullrequest publishes Tangled tickets and their immutable review rounds.
package pullrequest

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/lex/util"
	"github.com/bluesky-social/indigo/xrpc"
	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/reports"
	"github.com/updatecli/updatecli/pkg/plugins/resources/tangled/client"
	"github.com/updatecli/updatecli/pkg/plugins/scms/tangled"
	"github.com/updatecli/updatecli/pkg/plugins/utils/action"
	api "tangled.org/core/api/org_tangled"
	"tangled.org/core/lexutil"
)

const Kind = "tangled/pullrequest"

// Spec authenticates API writes separately from Git's SSH transport.
type Spec struct {
	// "pds" is the HTTPS URL of the bot's AT Protocol personal data server.
	PDS string `yaml:",omitempty" jsonschema:"required"`
	// "username" is the bot's AT Protocol handle or DID.
	Username string `yaml:",omitempty" jsonschema:"required"`
	// "password" is an app password for the PDS. Read it with requiredEnv.
	Password string `yaml:",omitempty" jsonschema:"required"`
	// "body" overrides the generated Markdown report.
	Body string `yaml:",omitempty"`
}

type Action struct {
	client         *client.Client
	spec           Spec
	scm            *tangled.Tangled
	source, target string
}

func New(raw any, g *tangled.Tangled) (*Action, error) {
	var s Spec
	if err := mapstructure.Decode(raw, &s); err != nil {
		return nil, err
	}
	if s.PDS == "" || s.Username == "" || s.Password == "" {
		return nil, fmt.Errorf("%s requires pds, username and password", Kind)
	}
	s.Username = strings.TrimPrefix(s.Username, "@")
	if _, err := syntax.ParseAtIdentifier(s.Username); err != nil {
		return nil, fmt.Errorf("invalid Tangled username: %w", err)
	}
	if err := client.ValidateEndpoint(s.PDS); err != nil {
		return nil, fmt.Errorf("invalid pds: %w", err)
	}
	_, source, target := g.GetBranches()
	if source == target {
		return nil, fmt.Errorf("%s requires a separate working branch", Kind)
	}
	return &Action{client: client.New(g.Spec.RepoSpec), spec: s, scm: g, source: source, target: target}, nil
}

type pull struct {
	closed bool
	key    string
	cid    string
	record *api.TrackTicket
	latest *api.ReviewPatch
}

// A ticket exists before its initial review round. Record its source on the
// ticket so an interrupted publication can be resumed after a restart.
func sourceMarker(repo, branch string) string {
	return "<!-- updatecli-tangled-source: " + url.QueryEscape(repo) + " " + url.QueryEscape(branch) + " -->"
}

var reportStart = regexp.MustCompile("(?m)^# [^\\n]*\\n\\nPipeline ID: `")

func splitReport(body string) (intro, report string) {
	loc := reportStart.FindStringIndex(body)
	if loc == nil {
		return "", body
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(body[:loc[0]]), "---")), body[loc[0]:]
}

func ticketKey(raw, did string) (string, error) {
	uri, err := syntax.ParseATURI(raw)
	if err != nil || uri.Authority().String() != did || uri.Collection().String() != api.TrackTicketNSID || uri.RecordKey() == "" {
		return "", fmt.Errorf("invalid Tangled ticket URI %q", raw)
	}
	return uri.RecordKey().String(), nil
}

// Pulls are tickets with a target branch. Only the patch identifies the
// source repository and branch, which may also belong to a fork.
// During recovery also look for a closed or merged review of this exact
// head, so a deliberate closure does not create another pull request.
func (a *Action) find(ctx context.Context, did, retryHead string) (*pull, error) {
	status := "open"
	if retryHead != "" {
		status = ""
	}
	author, err := a.client.AccountDID(ctx, a.spec.Username)
	if err != nil {
		return nil, err
	}
	index := a.client.Index()
	cursor := ""
	for {
		page, err := api.RepoListPulls(ctx, index, author, cursor, 100, 0, "desc", status, did)
		if err != nil {
			return nil, fmt.Errorf("list Tangled pulls: %w", err)
		}
		for _, item := range page.Items {
			// Some Bobbin versions return other authors despite the filter.
			if item == nil || item.Author == nil || *item.Author != author || item.Value == nil || (item.State != "open" && retryHead == "") {
				continue
			}
			ticket, ok := item.Value.Val.(*api.TrackTicket)
			if !ok || ticket.TargetBranch == nil || *ticket.TargetBranch != a.target {
				continue
			}
			rounds, err := api.TempReviewListPatches(ctx, index, "", 1, 0, "desc", item.Uri)
			if err != nil {
				return nil, fmt.Errorf("list Tangled review rounds: %w", err)
			}
			var patch *api.ReviewPatch
			if len(rounds.Items) != 0 && rounds.Items[0] != nil && rounds.Items[0].Value != nil {
				patch, _ = rounds.Items[0].Value.Val.(*api.ReviewPatch)
			}
			if patch == nil {
				if ticket.Body == nil || ticket.Body.MarkupMarkdown == nil || !strings.Contains(ticket.Body.MarkupMarkdown.Text, sourceMarker(did, a.source)) {
					continue
				}
			} else if patch.Source == nil || patch.Source.Repo != did || patch.Source.Branch != a.source {
				continue
			}
			if item.State != "open" {
				if patch != nil && patch.Head != nil && patch.Head.Oid == retryHead {
					return &pull{closed: true}, nil
				}
				continue
			}
			key, err := ticketKey(item.Uri, did)
			if err != nil {
				return nil, err
			}
			if item.Cid == nil || *item.Cid == "" {
				return nil, fmt.Errorf("missing CID for Tangled pull %s", key)
			}
			return &pull{key: key, cid: *item.Cid, record: ticket, latest: patch}, nil
		}
		if page.Cursor == nil || *page.Cursor == "" {
			return nil, nil
		}
		if *page.Cursor == cursor {
			return nil, fmt.Errorf("repeated cursor listing Tangled pulls")
		}
		cursor = *page.Cursor
	}
}

func (a *Action) report(out *reports.Action, p *pull) {
	out.Link = fmt.Sprintf("https://tangled.org/%s/%s/pulls/%s", a.scm.Spec.Owner, a.scm.Spec.Repository, p.key)
	if t := p.record.Title; t != nil && t.MarkupMarkdown_Inline != nil {
		out.Title = t.MarkupMarkdown_Inline.Text
	}
	if b := p.record.Body; b != nil && b.MarkupMarkdown != nil {
		out.Description = b.MarkupMarkdown.Text
	}
}

func (a *Action) CheckActionExist(ctx context.Context, out *reports.Action) error {
	repo, err := a.client.Resolve(ctx)
	if err != nil {
		return err
	}
	p, err := a.find(ctx, repo.DID, "")
	if err != nil {
		return err
	}
	if p != nil {
		a.report(out, p)
	}
	return nil
}

// A PDS session stays on the PDS. Each knot procedure requires its own
// short-lived token scoped to the repository DID and method.
type writer struct {
	client *client.Client
	pds    *lexutil.Client
	repo   client.Resolved
}

func (a *Action) login(ctx context.Context, repo client.Resolved) (*writer, error) {
	if repo.Knot == "" || strings.ContainsAny(repo.Knot, "/@?#") {
		return nil, fmt.Errorf("missing or invalid knot for %s", repo.DID)
	}
	pds := a.client.XRPC(a.spec.PDS)
	session, err := atproto.ServerCreateSession(ctx, pds, &atproto.ServerCreateSession_Input{
		Identifier: a.spec.Username, Password: a.spec.Password,
	})
	if err != nil {
		return nil, fmt.Errorf("Tangled PDS login: %w", err)
	}
	pds.Auth = &xrpc.AuthInfo{AccessJwt: session.AccessJwt}
	return &writer{client: a.client, pds: pds, repo: repo}, nil
}

func (w *writer) knot(ctx context.Context, method string) (*lexutil.Client, error) {
	token, err := atproto.ServerGetServiceAuth(ctx, w.pds, w.repo.DID, 0, method)
	if err != nil {
		return nil, fmt.Errorf("authorize %s: %w", method, err)
	}
	knot := w.client.XRPC("https://" + w.repo.Knot)
	knot.Auth = &xrpc.AuthInfo{AccessJwt: token.Token}
	return knot, nil
}

func (w *writer) save(ctx context.Context, p *pull) error {
	record := &util.LexiconTypeDecoder{Val: p.record}
	if p.key != "" {
		knot, err := w.knot(ctx, "com.atproto.repo.putRecord")
		if err != nil {
			return err
		}
		_, err = atproto.RepoPutRecord(ctx, knot, &atproto.RepoPutRecord_Input{
			Repo: w.repo.DID, Collection: api.TrackTicketNSID, Rkey: p.key, SwapRecord: &p.cid, Record: record,
		})
		return err
	}
	knot, err := w.knot(ctx, "com.atproto.repo.createRecord")
	if err != nil {
		return err
	}
	saved, err := atproto.RepoCreateRecord(ctx, knot, &atproto.RepoCreateRecord_Input{
		Repo: w.repo.DID, Collection: api.TrackTicketNSID, Record: record,
	})
	if err != nil {
		return err
	}
	p.cid = saved.Cid
	p.key, err = ticketKey(saved.Uri, w.repo.DID)
	return err
}

func (w *writer) submit(ctx context.Context, key, source, base, head string) error {
	knot, err := w.knot(ctx, api.ReviewSubmitPatchNSID)
	if err != nil {
		return err
	}
	_, err = api.ReviewSubmitPatch(ctx, knot, &api.ReviewSubmitPatch_Input{
		Repo: w.repo.DID,
		Patch: &api.ReviewSubmitPatch_Patch{
			Ticket: key, SourceRepo: w.repo.DID, SourceBranch: &source,
			Base: &api.GitOid{LexiconTypeID: api.GitOidNSID, Oid: base},
			Head: &api.GitOid{LexiconTypeID: api.GitOidNSID, Oid: head},
		},
	})
	return err
}

func (w *writer) rollback(ctx context.Context, p *pull) error {
	knot, err := w.knot(ctx, "com.atproto.repo.deleteRecord")
	if err != nil {
		return err
	}
	_, err = atproto.RepoDeleteRecord(ctx, knot, &atproto.RepoDeleteRecord_Input{
		Repo: w.repo.DID, Collection: api.TrackTicketNSID, Rkey: p.key, SwapRecord: &p.cid,
	})
	return err
}

func (a *Action) CreateAction(ctx context.Context, out *reports.Action, resetDescription bool) error {
	base, head, err := a.scm.PatchRange()
	if err != nil {
		return err
	}
	if base == head {
		return fmt.Errorf("no commits to submit for Tangled review")
	}
	repo, err := a.client.Resolve(ctx)
	if err != nil {
		return err
	}
	p, err := a.find(ctx, repo.DID, "")
	if err != nil {
		return err
	}
	return a.publish(ctx, out, resetDescription, repo, p, base, head)
}

// ReconcileAction recovers a missing ticket or review round after a push
// succeeded. Preserve existing ticket text when only the patch is missing.
func (a *Action) ReconcileAction(ctx context.Context, out *reports.Action) (bool, error) {
	base, head, titles, err := a.scm.PublishedChanges()
	if err != nil {
		return false, err
	}
	if head == "" {
		return false, a.CheckActionExist(ctx, out)
	}
	repo, err := a.client.Resolve(ctx)
	if err != nil {
		return false, err
	}
	p, err := a.find(ctx, repo.DID, head)
	if err != nil {
		return false, err
	}
	if p != nil {
		if p.closed {
			return false, nil
		}
		a.report(out, p)
		if p.latest != nil && p.latest.Head != nil && p.latest.Head.Oid == head {
			return false, nil
		}
		w, err := a.login(ctx, repo)
		if err != nil {
			return false, err
		}
		if err := w.submit(ctx, p.key, a.source, base, head); err != nil {
			return false, fmt.Errorf("submit Tangled patch: %w", err)
		}
		return true, nil
	}
	out.Targets = append(out.Targets, reports.ActionTarget{
		ID: out.ID, Title: "Changes", Description: "- " + strings.Join(titles, "\n- "),
	})
	if err := a.publish(ctx, out, false, repo, nil, base, head); err != nil {
		return false, err
	}
	return true, nil
}

func (a *Action) publish(ctx context.Context, out *reports.Action, resetDescription bool, repo client.Resolved, p *pull, base, head string) error {
	creating := p == nil
	if creating {
		p = &pull{record: &api.TrackTicket{CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), State: new("open"), TargetBranch: &a.target}}
	}
	var previous reports.Action
	a.report(&previous, p)
	title := cmp.Or(out.Title, out.PipelineTitle, previous.Title)
	if title == "" {
		return fmt.Errorf("missing Tangled pull request title")
	}
	body := a.spec.Body
	if body == "" {
		var err error
		markdown := out.ToActionsMarkdownString()
		intro := ""
		if !resetDescription && previous.Description != "" {
			var oldReport string
			intro, oldReport = splitReport(previous.Description)
			markdown, err = reports.MergeFromMarkdown(oldReport, markdown)
			if err != nil {
				return err
			}
		}

		body, err = action.GeneratePullRequestBodyMarkdown(intro, markdown)
		if err != nil {
			return err
		}
	}
	marker := sourceMarker(repo.DID, a.source)
	if creating || strings.Contains(previous.Description, marker) {
		body += "\n" + marker
	}
	changed := creating || previous.Title != title || previous.Description != body
	patch := p.latest
	submit := patch == nil || patch.Base == nil || patch.Head == nil || patch.Base.Oid != base || patch.Head.Oid != head
	if !changed && !submit {
		a.report(out, p)
		return nil
	}
	w, err := a.login(ctx, repo)
	if err != nil {
		return err
	}
	if changed {
		p.record.Title = &api.TrackTicket_Title{MarkupMarkdown_Inline: &api.MarkupMarkdown_Inline{Text: title}}
		p.record.Body = &api.TrackTicket_Body{MarkupMarkdown: &api.MarkupMarkdown{Text: body}}
		if err := w.save(ctx, p); err != nil {
			return fmt.Errorf("save Tangled pull request: %w", err)
		}
	}
	if submit {
		if err := w.submit(ctx, p.key, a.source, base, head); err != nil {
			// A ticket without an initial round isn't a usable pull request.
			if creating {
				if cleanup := w.rollback(ctx, p); cleanup != nil {
					return fmt.Errorf("submit Tangled patch: %w (remove empty ticket %s: %v)", err, p.key, cleanup)
				}
			}
			return fmt.Errorf("submit Tangled patch: %w", err)
		}
	}
	a.report(out, p)
	return nil
}

func (a *Action) CleanAction(ctx context.Context, out *reports.Action) error {
	return a.cleanAction(ctx, out, a.scm.WorkingBranchEmpty)
}

func (a *Action) cleanAction(ctx context.Context, out *reports.Action, branchEmpty func() (bool, error)) error {
	empty, err := branchEmpty()
	if err != nil || !empty {
		return err
	}
	repo, err := a.client.Resolve(ctx)
	if err != nil {
		return err
	}
	p, err := a.find(ctx, repo.DID, "")
	if err != nil || p == nil {
		return err
	}
	w, err := a.login(ctx, repo)
	if err != nil {
		return err
	}
	// Recheck after ticket lookup and authentication. The ticket CID guards
	// edits, but does not detect a concurrent push to the Git branch.
	empty, err = branchEmpty()
	if err != nil || !empty {
		return err
	}
	p.record.State = new("closed")
	if err := w.save(ctx, p); err != nil {
		return fmt.Errorf("close Tangled pull: %w", err)
	}
	out.Link = ""
	out.Description = "Closed empty Tangled pull request"
	return nil
}
