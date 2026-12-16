package tangled

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/client"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/plumbing/protocol"
	"github.com/go-git/go-git/v6/plumbing/transport"
	"github.com/go-git/go-git/v6/plumbing/transport/ssh"
	"github.com/updatecli/updatecli/pkg/plugins/scms/git/sign"
)

// Bound both connection setup and subsequent SSH protocol I/O.
func dialKnot(ctx context.Context, network, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

type knotSSH struct{ *ssh.Transport }

// The knot accepts GIT_PROTOCOL but doesn't acknowledge the SSH env request.
// Use Git protocol v0 so go-git starts upload-pack without waiting for a reply.
func (k knotSSH) Handshake(ctx context.Context, req *transport.Request) (transport.Session, error) {
	request := *req
	request.Protocol = protocol.V0
	return k.Transport.Handshake(ctx, &request)
}

// Tangled's new repositories use SHA-256, while migrated repositories use
// SHA-1. Unlike v5, go-git v6 negotiates the format per repository.
func (g *Tangled) sshOptions() ([]client.Option, error) {
	options := ssh.Options{DialContext: dialKnot}
	switch {
	case g.Spec.SSHKey != "":
		raw := strings.TrimSpace(g.Spec.SSHKey)
		data := []byte(raw)
		if !strings.HasPrefix(raw, "-----BEGIN ") {
			decoded, err := base64.StdEncoding.DecodeString(raw)
			if err != nil {
				return nil, fmt.Errorf("Tangled sshkey must contain an OpenSSH or PEM private key, optionally base64-encoded")
			}
			data = decoded
		}
		key, err := ssh.NewPublicKeys("git", data, "")
		if err != nil {
			return nil, fmt.Errorf("invalid Tangled sshkey: expected an unencrypted private key")
		}
		options.ClientConfig = key.ClientConfig
	case g.Spec.SSHKeyPath != "":
		key, err := ssh.NewPublicKeysFromFile("git", g.Spec.SSHKeyPath, "")
		if err != nil {
			return nil, fmt.Errorf("load Tangled SSH key: %w", err)
		}
		options.ClientConfig = key.ClientConfig
	}
	return []client.Option{client.WithTransport("ssh", knotSSH{ssh.NewTransport(options)})}, nil
}

func (g *Tangled) Clean() error { return os.RemoveAll(g.GetDirectory()) }

func (g *Tangled) Clone() (string, error) {
	opts, err := g.sshOptions()
	if err != nil {
		return "", err
	}
	dir := g.GetDirectory()
	r, err := git.PlainClone(dir, &git.CloneOptions{
		URL: g.GetURL(), ReferenceName: plumbing.NewBranchReferenceName(g.Spec.Branch), ClientOptions: opts,
	})
	if errors.Is(err, git.ErrTargetDirNotEmpty) {
		r, err = g.open()
		if err != nil {
			return "", err
		}
		defer r.Close()
		err = r.Fetch(&git.FetchOptions{ClientOptions: opts, Prune: true})
		if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
			return "", err
		}
		return dir, nil
	}
	if err != nil {
		return "", fmt.Errorf("clone Tangled repository: %w", err)
	}
	return dir, r.Close()
}

func (g *Tangled) open() (*git.Repository, error) {
	r, err := git.PlainOpen(g.GetDirectory())
	if err != nil {
		return nil, err
	}
	remote, err := r.Remote(git.DefaultRemoteName)
	if err != nil || !slices.Equal(remote.Config().URLs, []string{g.GetURL()}) {
		_ = r.Close()
		return nil, fmt.Errorf("Tangled checkout %q has no matching origin", g.GetDirectory())
	}
	return r, nil
}

func tracking(branch string) plumbing.ReferenceName {
	return plumbing.NewRemoteReferenceName(git.DefaultRemoteName, branch)
}

func commitAt(r *git.Repository, name plumbing.ReferenceName) (*object.Commit, error) {
	ref, err := r.Reference(name, true)
	if err != nil {
		return nil, err
	}
	return r.CommitObject(ref.Hash())
}

// Checkout runs before each resource and again before publication. Keep the
// commits from earlier targets, even when the handler has been rebuilt.
func (g *Tangled) Checkout() error {
	r, err := g.open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := r.Worktree()
	if err != nil {
		return err
	}
	base, err := commitAt(r, tracking(g.Spec.Branch))
	if err != nil {
		return err
	}
	branch := plumbing.NewBranchReferenceName(g.working)
	local, err := commitAt(r, branch)
	if err != nil && !errors.Is(err, plumbing.ErrReferenceNotFound) {
		return err
	}
	remote, err := commitAt(r, tracking(g.working))
	if err != nil && !errors.Is(err, plumbing.ErrReferenceNotFound) {
		return err
	}
	start := local
	if local == nil {
		start = remote
	} else if remote != nil && remote.Hash != local.Hash {
		ahead, err := local.IsAncestor(remote)
		if err != nil {
			return err
		}
		if ahead {
			start = remote
		}
	}
	if start != nil && g.force && g.working != g.Spec.Branch {
		contains, err := base.IsAncestor(start)
		if err != nil {
			return err
		}
		if !contains {
			start = base
		}
	}
	if start == nil {
		start = base
	}
	// Shell targets can write files even during diff. Discard these
	// uncommitted changes only in Updatecli's temporary working copy.
	if local == nil {
		return w.Checkout(&git.CheckoutOptions{Create: true, Branch: branch, Hash: start.Hash, Force: g.temporary})
	}
	if err := w.Checkout(&git.CheckoutOptions{Branch: branch, Force: g.temporary}); err != nil {
		return err
	}
	if start.Hash != local.Hash {
		return w.Reset(&git.ResetOptions{Mode: git.MergeReset, Commit: start.Hash})
	}
	return nil
}

func (g *Tangled) Add(files []string) error {
	r, err := g.open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := r.Worktree()
	if err != nil {
		return err
	}
	for _, file := range files {
		if filepath.IsAbs(file) {
			file, err = filepath.Rel(g.GetDirectory(), file)
			if err != nil {
				return err
			}
		}
		if !filepath.IsLocal(file) {
			return fmt.Errorf("path %q outside Tangled checkout", file)
		}
		if _, err := w.Add(filepath.ToSlash(file)); err != nil {
			return err
		}
	}
	return nil
}

func (g *Tangled) GetChangedFiles(dir string) ([]string, error) {
	r, err := git.PlainOpen(dir)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	w, err := r.Worktree()
	if err != nil {
		return nil, err
	}
	status, err := w.Status()
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(status))
	for name := range status {
		files = append(files, name)
	}
	return files, nil
}

func (g *Tangled) Commit(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	msg, err := g.Spec.CommitMessage.Generate(message)
	if err != nil {
		return err
	}
	r, err := g.open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := commitWorktree(*r)
	if err != nil {
		return err
	}
	opts := &git.CommitOptions{Author: &object.Signature{Name: g.Spec.User, Email: g.Spec.Email, When: time.Now()}}
	if g.Spec.GPG.SigningKey != "" {
		// The shared loader assumes an armored ring always contains a key.
		entities, err := openpgp.ReadArmoredKeyRing(strings.NewReader(g.Spec.GPG.SigningKey))
		if err != nil {
			return fmt.Errorf("load Tangled commit signing key: %w", err)
		}
		if len(entities) == 0 {
			return fmt.Errorf("load Tangled commit signing key: GPG key ring contains no keys")
		}
		key, err := sign.GetCommitSignKey(g.Spec.GPG.SigningKey, g.Spec.GPG.Passphrase)
		if err != nil {
			return fmt.Errorf("load Tangled commit signing key: %w", err)
		}
		if err := key.DecryptPrivateKeys([]byte(g.Spec.GPG.Passphrase)); err != nil {
			return fmt.Errorf("unlock Tangled commit signing key: %w", err)
		}
		opts.Signer = gpgSigner{key}
	} else {
		// go-git ignores errors reading global config and can otherwise commit
		// unsigned despite a local commit.gpgSign=true requirement.
		cfg, err := r.Config()
		if err != nil {
			return err
		}
		if cfg.Commit.GpgSign == config.OptBoolTrue {
			return fmt.Errorf("%w for Tangled checkout %q with commit.gpgSign enabled. Configure spec.gpg.signingkey with an armored GPG private key", git.ErrNoObjectSigner, g.GetDirectory())
		}
	}
	if g.Spec.CommitMessage.IsSquash() {
		base, _, err := g.patchRange(r)
		if err != nil {
			return err
		}
		opts.Parents = []plumbing.Hash{base}
	}
	_, err = w.Commit(msg, opts)
	if errors.Is(err, git.ErrNoObjectSigner) {
		return fmt.Errorf("%w for Tangled checkout %q with commit.gpgSign enabled. Configure spec.gpg.signingkey with an armored GPG private key", git.ErrNoObjectSigner, g.GetDirectory())
	}
	return err
}

func (g *Tangled) patchRange(r *git.Repository) (plumbing.Hash, plumbing.Hash, error) {
	head, err := commitAt(r, plumbing.NewBranchReferenceName(g.working))
	if err != nil {
		return plumbing.ZeroHash, plumbing.ZeroHash, err
	}
	target, err := commitAt(r, tracking(g.Spec.Branch))
	if err != nil {
		return plumbing.ZeroHash, plumbing.ZeroHash, err
	}
	bases, err := target.MergeBase(head)
	if err != nil {
		return plumbing.ZeroHash, plumbing.ZeroHash, err
	}
	if len(bases) == 0 {
		return plumbing.ZeroHash, plumbing.ZeroHash, fmt.Errorf("no merge base for Tangled pull request")
	}
	return bases[0].Hash, head.Hash, nil
}

// PatchRange returns the immutable pair of commits for a Tangled review round.
func (g *Tangled) PatchRange() (base, head string, err error) {
	r, err := g.open()
	if err != nil {
		return "", "", err
	}
	defer r.Close()
	b, h, err := g.patchRange(r)
	return b.String(), h.String(), err
}

func (g *Tangled) remoteHead(r *git.Repository) (*plumbing.Reference, error) {
	opts, err := g.sshOptions()
	if err != nil {
		return nil, err
	}
	remote, err := r.Remote(git.DefaultRemoteName)
	if err != nil {
		return nil, err
	}
	refs, err := remote.List(&git.ListOptions{ClientOptions: opts})
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if ref.Name() == plumbing.NewBranchReferenceName(g.working) {
			return ref, nil
		}
	}
	return nil, nil
}

func (g *Tangled) IsRemoteWorkingBranchExist() (bool, error) {
	r, err := g.open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	ref, err := g.remoteHead(r)
	return ref != nil, err
}

func (g *Tangled) IsRemoteBranchUpToDate() (bool, error) {
	r, err := g.open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	local, err := r.Reference(plumbing.NewBranchReferenceName(g.working), true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	remote, err := g.remoteHead(r)
	if err != nil {
		return false, err
	}
	if remote == nil {
		remote, err = r.Reference(tracking(g.Spec.Branch), true)
		if err != nil {
			return false, err
		}
	}
	return local.Hash() == remote.Hash(), nil
}

func (g *Tangled) push(ref plumbing.ReferenceName) (bool, error) {
	if err := ref.Validate(); err != nil {
		return false, err
	}
	r, err := g.open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	opts, err := g.sshOptions()
	if err != nil {
		return false, err
	}
	push := &git.PushOptions{ClientOptions: opts, RefSpecs: []config.RefSpec{config.RefSpec(ref + ":" + ref)}}
	reset := false
	if g.force && ref.IsBranch() {
		old, err := commitAt(r, tracking(ref.Short()))
		if err != nil && !errors.Is(err, plumbing.ErrReferenceNotFound) {
			return false, err
		}
		if old != nil {
			tip, err := commitAt(r, ref)
			if err != nil {
				return false, err
			}
			ancestor, err := old.IsAncestor(tip)
			if err != nil {
				return false, err
			}
			if !ancestor {
				reset = true
				push.ForceWithLease = &git.ForceWithLease{RefName: ref, Hash: old.Hash}
			}
		}
	}
	if err := r.Push(push); err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return false, fmt.Errorf("push Tangled ref %s: %w", ref, err)
	}
	return reset, nil
}

func (g *Tangled) Push() (bool, error) { return g.push(plumbing.NewBranchReferenceName(g.working)) }

func (g *Tangled) PushBranch(branch string) error {
	_, err := g.push(plumbing.NewBranchReferenceName(branch))
	return err
}

func (g *Tangled) PushTag(tag string) error {
	_, err := g.push(plumbing.NewTagReferenceName(tag))
	return err
}

// emptyBranch returns the working ref only when it matches the target and
// the last fetched or pushed state. A skipped checkout or a failed reset
// push must leave the previous review open.
func (g *Tangled) emptyBranch(r *git.Repository) (*plumbing.Reference, error) {
	if g.working == g.Spec.Branch {
		return nil, nil
	}
	local, err := r.Reference(plumbing.NewBranchReferenceName(g.working), true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	base, err := r.Reference(tracking(g.Spec.Branch), true)
	if err != nil || local.Hash() != base.Hash() {
		return nil, err
	}
	tracked, err := r.Reference(tracking(g.working), true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return local, nil
	}
	if err != nil || tracked.Hash() != local.Hash() {
		return nil, err
	}
	return local, nil
}

func (g *Tangled) liveEmptyBranch(r *git.Repository) (*plumbing.Reference, error) {
	local, err := g.emptyBranch(r)
	if err != nil || local == nil {
		return nil, err
	}
	opts, err := g.sshOptions()
	if err != nil {
		return nil, err
	}
	origin, err := r.Remote(git.DefaultRemoteName)
	if err != nil {
		return nil, err
	}
	refs, err := origin.List(&git.ListOptions{ClientOptions: opts})
	if err != nil {
		return nil, err
	}
	var working, target plumbing.Hash
	for _, ref := range refs {
		switch ref.Name() {
		case plumbing.NewBranchReferenceName(g.working):
			working = ref.Hash()
		case plumbing.NewBranchReferenceName(g.Spec.Branch):
			target = ref.Hash()
		}
	}
	if working != local.Hash() || target != local.Hash() {
		return nil, nil
	}
	return local, nil
}

func (g *Tangled) WorkingBranchEmpty() (bool, error) {
	r, err := g.open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	ref, err := g.liveEmptyBranch(r)
	return ref != nil, err
}

func (g *Tangled) CleanWorkingBranch() (bool, error) {
	r, err := g.open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	local, err := g.liveEmptyBranch(r)
	if err != nil || local == nil {
		return false, err
	}
	remote, err := g.remoteHead(r)
	if err != nil || remote == nil || remote.Hash() != local.Hash() {
		return false, err
	}
	opts, err := g.sshOptions()
	if err != nil {
		return false, err
	}
	err = r.Push(&git.PushOptions{
		ClientOptions:     opts,
		RefSpecs:          []config.RefSpec{config.RefSpec(":" + remote.Name())},
		RequireRemoteRefs: []config.RefSpec{config.RefSpec(local.Hash().String() + ":" + remote.Name().String())},
	})
	return err == nil, err
}

// PublishedChanges returns the range and commit titles of a previously
// pushed automation branch. A local-only commit, an empty diff or a branch
// with unrelated commits must not trigger a review on an unchanged run.
func (g *Tangled) PublishedChanges() (base, head string, titles []string, err error) {
	r, err := g.open()
	if err != nil {
		return "", "", nil, err
	}
	defer r.Close()
	remote, err := commitAt(r, tracking(g.working))
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return "", "", nil, nil
	}
	if err != nil {
		return "", "", nil, err
	}
	local, err := r.Reference(plumbing.NewBranchReferenceName(g.working), true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return "", "", nil, nil
	}
	if err != nil {
		return "", "", nil, err
	}
	target, err := commitAt(r, tracking(g.Spec.Branch))
	if err != nil {
		return "", "", nil, err
	}
	if local.Hash() != remote.Hash || remote.TreeHash == target.TreeHash {
		return "", "", nil, nil
	}
	bases, err := target.MergeBase(remote)
	if err != nil {
		return "", "", nil, err
	}
	if len(bases) == 0 || bases[0].TreeHash == remote.TreeHash {
		return "", "", nil, nil
	}
	mergeBase := bases[0]
	for c := remote; c.Hash != mergeBase.Hash; {
		if c.NumParents() != 1 || c.Author.Email != g.Spec.Email || c.Author.Name != g.Spec.User {
			return "", "", nil, nil
		}
		if g.Spec.GPG.SigningKey != "" {
			if _, err := c.Verify(g.Spec.GPG.SigningKey); err != nil {
				return "", "", nil, fmt.Errorf("verify Tangled recovery commit %s: %w", c.Hash, err)
			}
		}
		title, _, _ := strings.Cut(c.Message, "\n")
		titles = append(titles, title)
		c, err = c.Parent(0)
		if err != nil {
			return "", "", nil, err
		}
	}
	slices.Reverse(titles)
	return mergeBase.Hash.String(), remote.Hash.String(), titles, nil
}
