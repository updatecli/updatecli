package pullrequest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/reports"
	"github.com/updatecli/updatecli/pkg/plugins/scms/tangled"
	api "tangled.org/core/api/org_tangled"
)

func testJWT(expires time.Time) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, expires.Unix())))
	return "header." + payload + ".signature"
}

func TestRecoverAction(t *testing.T) {
	const did = "did:plc:project"
	const uri = "at://" + did + "/org.tangled.track.ticket/abc"
	const base, head = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	jwt := testJWT(time.Now().Add(time.Hour))

	var ticket *api.TrackTicket
	var state string
	var round *api.ReviewSubmitPatch_Patch
	var writes []string
	sessionsCreated := 0

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimPrefix(r.URL.Path, "/xrpc/")
		switch method {
		case "org.tangled.repo.getRepoByName":
			fmt.Fprintf(w, `{"uri":"at://%s/org.tangled.repo.manifest/self","knot":%q}`, did, r.Host)
		case "org.tangled.repo.listPulls":
			status := r.URL.Query().Get("status")
			if ticket == nil || (status != "" && status != state) {
				fmt.Fprint(w, `{"items":[]}`)
				return
			}
			record, err := json.Marshal(ticket)
			assert.NoError(t, err)
			fmt.Fprintf(w, `{"items":[{"uri":%q,"author":"did:plc:bot","cid":"current","state":%q,"value":%s}]}`, uri, state, record)
		case "org.tangled.temp.review.listPatches":
			if round == nil {
				fmt.Fprint(w, `{"items":[]}`)
				return
			}
			fmt.Fprintf(w, `{"items":[{"value":{"$type":"org.tangled.review.patch","base":{"oid":%q},"head":{"oid":%q},"source":{"repo":%q,"branch":%q}}}]}`,
				round.Base.Oid, round.Head.Oid, did, *round.SourceBranch)
		case "com.atproto.server.createSession":
			sessionsCreated++
			fmt.Fprintf(w, `{"accessJwt":%q,"did":"did:plc:bot"}`, jwt)
		case "com.atproto.server.getServiceAuth":
			assert.Equal(t, "Bearer "+jwt, r.Header.Get("Authorization"))
			fmt.Fprintf(w, `{"token":%q}`, r.URL.Query().Get("lxm"))
		default:
			writes = append(writes, method)
			var body struct {
				Record *api.TrackTicket
				Patch  *api.ReviewSubmitPatch_Patch
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			switch method {
			case "com.atproto.repo.createRecord":
				ticket, state = body.Record, "open"
				fmt.Fprintf(w, `{"uri":%q,"cid":"current"}`, uri)
			case "org.tangled.review.submitPatch":
				round = body.Patch
				fmt.Fprint(w, `{}`)
			default:
				t.Errorf("unexpected write %q", method)
			}
		}
	}))
	defer srv.Close()

	g, err := tangled.New(map[string]any{"owner": "did:plc:owner", "repository": "project", "apiurl": srv.URL}, "test")
	require.NoError(t, err)
	a, err := New(Spec{Username: "did:plc:bot", Password: "app password", PDS: srv.URL, Body: "report"}, g)
	require.NoError(t, err)
	a.client.HTTP.Transport = srv.Client().Transport

	pushed := func(b, h string) func() (string, string, bool, error) {
		return func() (string, string, bool, error) { return b, h, true, nil }
	}
	unverified := func() (string, string, bool, error) { return "", "", false, nil }

	// Nothing verified to recover: no write, whatever exists.
	published, err := a.recoverAction(t.Context(), &reports.Action{Title: "Update"}, unverified)
	require.NoError(t, err)
	require.False(t, published)
	require.Empty(t, writes)

	// A pushed branch without any pull request gets one.
	out := reports.Action{Title: "Update"}
	published, err = a.recoverAction(t.Context(), &out, pushed(base, head))
	require.NoError(t, err)
	require.True(t, published)
	require.Equal(t, []string{"com.atproto.repo.createRecord", "org.tangled.review.submitPatch"}, writes)
	require.Equal(t, head, round.Head.Oid)
	require.Equal(t, "https://tangled.org/did:plc:owner/project/pulls/abc", out.Link)

	// The latest round already matches what was pushed.
	writes = nil
	out = reports.Action{}
	published, err = a.recoverAction(t.Context(), &out, pushed(base, head))
	require.NoError(t, err)
	require.False(t, published)
	require.Empty(t, writes)
	require.Equal(t, "https://tangled.org/did:plc:owner/project/pulls/abc", out.Link, "the existing pull request is reported")

	// A push whose round failed gets a new round, without editing the ticket.
	const next = "3333333333333333333333333333333333333333"
	published, err = a.recoverAction(t.Context(), &reports.Action{}, pushed(base, next))
	require.NoError(t, err)
	require.True(t, published)
	require.Equal(t, []string{"org.tangled.review.submitPatch"}, writes)
	require.Equal(t, next, round.Head.Oid)
	require.Equal(t, 1, sessionsCreated, "pull requests of one account share a PDS session")

	// A review closed at the pushed head stays closed.
	writes = nil
	state = "closed"
	published, err = a.recoverAction(t.Context(), &reports.Action{Title: "Update"}, pushed(base, next))
	require.NoError(t, err)
	require.False(t, published)
	require.Empty(t, writes)

	// A review closed at an older head doesn't hold back newer work.
	const newer = "4444444444444444444444444444444444444444"
	published, err = a.recoverAction(t.Context(), &reports.Action{Title: "Update"}, pushed(base, newer))
	require.NoError(t, err)
	require.True(t, published)
	require.Equal(t, []string{"com.atproto.repo.createRecord", "org.tangled.review.submitPatch"}, writes)
}

func TestSessionCache(t *testing.T) {
	now := time.Now()
	c := sessionCache{entries: map[string]session{}}

	c.put("short", testJWT(now.Add(time.Minute)))
	_, ok := c.get("short", now)
	require.False(t, ok, "a session about to expire isn't reused")

	c.put("valid", testJWT(now.Add(time.Hour)))
	jwt, ok := c.get("valid", now)
	require.True(t, ok)
	require.Equal(t, testJWT(now.Add(time.Hour)), jwt)

	c.forget("valid")
	_, ok = c.get("valid", now)
	require.False(t, ok)

	c.put("opaque", "not a jwt")
	_, ok = c.get("opaque", now)
	require.False(t, ok, "a token without a readable expiry isn't cached")

	require.NotEqual(t, sessionKey("https://pds.test", "bot", "old"), sessionKey("https://pds.test", "bot", "new"))
	require.Equal(t, sessionKey("https://pds.test/", "bot", "secret"), sessionKey("https://pds.test", "bot", "secret"))
}
