// Package client resolves Tangled repositories through the public Bobbin index.
package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/xrpc"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	api "tangled.org/core/api/org_tangled"
	"tangled.org/core/lexutil"
)

var (
	repoName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)
	// Handles hosted by bsky.social only resolve through their well-known document.
	defaultSkipDNSSuffixes = []string{".bsky.social"}
)

type RepoSpec struct {
	// "owner" is the owner's AT Protocol handle or DID.
	Owner string `yaml:",omitempty" jsonschema:"required"`
	// "repository" is the repository name, without the owner.
	Repository string `yaml:",omitempty" jsonschema:"required"`
	// "apiurl" is the HTTPS URL of the Bobbin index. Defaults to https://api.tangled.org.
	APIURL string `yaml:",omitempty"`
}

func (r *RepoSpec) Validate() error {
	r.Owner = strings.TrimPrefix(r.Owner, "@")
	if _, err := syntax.ParseAtIdentifier(r.Owner); err != nil {
		return fmt.Errorf("invalid Tangled owner: %w", err)
	}
	r.Repository = strings.TrimSuffix(r.Repository, ".git")
	if !repoName.MatchString(r.Repository) {
		return fmt.Errorf("invalid Tangled repository name %q", r.Repository)
	}
	if r.APIURL == "" {
		r.APIURL = "https://api.tangled.org"
	}
	return ValidateEndpoint(r.APIURL)
}

func ValidateEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return fmt.Errorf("expected an HTTPS endpoint without credentials, query or fragment")
	}
	return nil
}

type Client struct {
	HTTP *http.Client
	repo RepoSpec
	// skipDNSSuffixes lists the handle domains resolved only through their
	// HTTPS well-known document.
	skipDNSSuffixes []string
}

func New(repo RepoSpec) *Client {
	h := httpclient.NewUncachedRetryClient()
	h.Timeout = 30 * time.Second
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{HTTP: h, repo: repo, skipDNSSuffixes: defaultSkipDNSSuffixes}
}

// XRPC shares the HTTP transport but keeps credentials scoped to a single
// service. The index and the knot never receive the PDS session.
func (c *Client) XRPC(endpoint string) *lexutil.Client {
	return &lexutil.Client{Client: xrpc.Client{Host: strings.TrimRight(endpoint, "/"), Client: c.HTTP}}
}

func (c *Client) Index() *lexutil.Client { return c.XRPC(c.repo.APIURL) }

type Resolved struct {
	DID  string
	Knot string
}

// AccountDID resolves a handle the way the AT Protocol defines it: a DNS TXT record
// on the handle's domain, then its HTTPS well-known document. No third-party
// resolution service learns which accounts Updatecli looks up. A DID supplied by
// the manifest needs no lookup.
func (c *Client) AccountDID(ctx context.Context, account string) (string, error) {
	if strings.HasPrefix(account, "did:") {
		return account, nil
	}
	handle, err := syntax.ParseHandle(account)
	if err != nil {
		return "", fmt.Errorf("resolve Tangled account %q: %w", account, err)
	}
	directory := identity.BaseDirectory{
		HTTPClient:            *c.HTTP,
		TryAuthoritativeDNS:   true,
		SkipDNSDomainSuffixes: c.skipDNSSuffixes,
	}
	did, err := directory.ResolveHandle(ctx, handle)
	if err != nil {
		return "", fmt.Errorf("resolve Tangled account %q: %w", account, err)
	}
	// ResolveHandle returns no error for an unknown handle when DNS is skipped.
	if did == "" {
		return "", fmt.Errorf("resolve Tangled account %q: %w", account, identity.ErrHandleNotFound)
	}
	return did.String(), nil
}

func (c *Client) Resolve(ctx context.Context) (Resolved, error) {
	owner, err := c.AccountDID(ctx, c.repo.Owner)
	if err != nil {
		return Resolved{}, err
	}
	record, err := api.RepoGetRepoByName(ctx, c.Index(), c.repo.Repository, owner)
	if err != nil {
		return Resolved{}, fmt.Errorf("resolve Tangled repository: %w", err)
	}
	uri, err := syntax.ParseATURI(record.Uri)
	if err != nil || !uri.Authority().IsDID() || uri.Collection().String() != api.RepoManifestNSID {
		return Resolved{}, fmt.Errorf("invalid Tangled repository URI %q", record.Uri)
	}
	res := Resolved{DID: uri.Authority().String()}
	if record.Knot != nil {
		res.Knot = *record.Knot
	}
	return res, nil
}
