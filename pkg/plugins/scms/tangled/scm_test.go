package tangled

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	server "github.com/gliderlabs/ssh"
	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/format/config"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/plumbing/transport"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestNew(t *testing.T) {
	g, err := New(map[string]any{"owner": "@alice.tngl.sh", "repository": "project.git"}, "test")
	require.NoError(t, err)
	require.Equal(t, "git@tangled.org:alice.tngl.sh/project", g.GetURL())
	require.Equal(t, "tangled.org/alice.tngl.sh/project@main", g.Summary())
	require.Equal(t, "updatecli_main_test", g.working)
	require.True(t, g.force)
	g, err = New(map[string]any{"owner": "did:plc:alice", "repository": "project", "branch": "stable", "workingbranch": false}, "test")
	require.NoError(t, err)
	require.Equal(t, "stable", g.working)
	require.False(t, g.force)
	for _, bad := range []map[string]any{
		{"owner": "", "repository": "repo"},
		{"owner": "alice.tngl.sh", "repository": "../repo"},
		{"owner": "alice.tngl.sh", "repository": "repo", "branch": "../foo"},
		{"owner": "alice.tngl.sh", "repository": "repo", "knot": "git@example.com:22"},
		{"owner": "alice.tngl.sh", "repository": "repo", "knot": "host:65536"},
		{"owner": "alice.tngl.sh", "repository": "repo", "sshkey": "private key", "sshkeypath": "id_ed25519"},
	} {
		_, err := New(bad, "test")
		require.Error(t, err)
	}
}

func TestDefaultDirectoryDistinguishesSSHOrigins(t *testing.T) {
	makeSCM := func(knot string) *Tangled {
		t.Helper()
		g, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "knot": knot}, "test")
		require.NoError(t, err)
		return g
	}
	a := makeSCM("knot.example:2222")
	b := makeSCM("knot.example_2222")
	require.NotEqual(t, a.GetURL(), b.GetURL())
	require.NotEqual(t, a.GetDirectory(), b.GetDirectory())
	require.Equal(t, a.GetDirectory(), makeSCM("knot.example:2222").GetDirectory())
}

func TestInvalidSSHKey(t *testing.T) {
	for _, value := range []string{"invalid-base64", base64.StdEncoding.EncodeToString([]byte("invalid key")), "-----BEGIN OPENSSH PRIVATE KEY-----\nmalformed"} {
		g, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "sshkey": value}, "test")
		require.NoError(t, err)
		_, err = g.sshOptions()
		require.ErrorContains(t, err, "sshkey")
		require.NotContains(t, err.Error(), value)
	}
}

// Serve a repository through an SSH session accepting only our throwaway key.
func serveSSH(t *testing.T, remote *git.Repository) (host, keyPath string) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	block, err := ssh.MarshalPrivateKey(key, "test")
	require.NoError(t, err)
	keyPath = filepath.Join(t.TempDir(), "private key")
	require.NoError(t, os.WriteFile(keyPath, pem.EncodeToMemory(block), 0600))
	user, err := ssh.NewSignerFromKey(key)
	require.NoError(t, err)
	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(hostKey)
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	host = listener.Addr().String()
	known := filepath.Join(t.TempDir(), "known_hosts")
	require.NoError(t, os.WriteFile(known, []byte(knownhosts.Line([]string{host}, signer.PublicKey())+"\n"), 0600))
	t.Setenv("SSH_KNOWN_HOSTS", known)
	s := &server.Server{
		HostSigners: []server.Signer{signer},
		PublicKeyHandler: func(ctx server.Context, k server.PublicKey) bool {
			return ctx.User() == "git" && server.KeysEqual(k, user.PublicKey())
		},
		Handler: func(sess server.Session) {
			// A knot doesn't send an acknowledgement for SSH env requests.
			if env := sess.Environ(); len(env) != 0 {
				t.Errorf("unexpected SSH environment %v", env)
			}
			cmd := sess.Command()
			if len(cmd) != 2 || cmd[1] != "/alice.tngl.sh/project" {
				t.Errorf("unexpected command %v", cmd)
				return
			}
			switch cmd[0] {
			case transport.UploadPackService:
				_ = transport.UploadPack(sess.Context(), remote.Storer, io.NopCloser(sess), sess, nil)
			case transport.ReceivePackService:
				_ = transport.ReceivePack(sess.Context(), remote.Storer, io.NopCloser(sess), sess, nil)
			default:
				t.Errorf("unexpected service %s", cmd[0])
			}
		},
	}
	go func() { _ = s.Serve(listener) }()
	t.Cleanup(func() { _ = s.Close() })
	return host, keyPath
}

func TestSSH(t *testing.T) {
	for _, format := range []config.ObjectFormat{config.SHA1, config.SHA256} {
		t.Run(string(format), func(t *testing.T) {
			remoteDir := t.TempDir()
			remote, err := git.PlainInit(remoteDir, false, git.WithObjectFormat(format))
			require.NoError(t, err)
			t.Cleanup(func() { _ = remote.Close() })
			w, err := commitWorktree(*remote)
			require.NoError(t, err)
			seed, err := w.Commit("initial", &git.CommitOptions{AllowEmptyCommits: true, Author: &object.Signature{Name: "Alice", Email: "a@example.com", When: time.Now()}})
			require.NoError(t, err)
			require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, seed)))
			host, key := serveSSH(t, remote)
			t.Setenv("SSH_AUTH_SOCK", "")
			data, err := os.ReadFile(key)
			require.NoError(t, err)
			spec := map[string]any{"owner": "alice.tngl.sh", "repository": "project", "knot": host}
			for i, credential := range []struct{ field, value string }{
				{"sshkeypath", key},
				{"sshkey", string(data)},
				{"sshkey", base64.StdEncoding.EncodeToString(data) + "\n"},
			} {
				spec["directory"] = t.TempDir()
				spec[credential.field] = credential.value
				g, err := New(spec, fmt.Sprintf("credential-%d", i))
				require.NoError(t, err)
				delete(spec, credential.field)
				_, err = g.Clone()
				require.NoError(t, err)
				require.NoError(t, g.Checkout())
				// Branch creation uses the same credentials as clone.
				require.NoError(t, g.PushBranch(g.working))
			}
			spec["directory"] = t.TempDir()
			spec["sshkey"] = base64.StdEncoding.EncodeToString(data)
			g, err := New(spec, "test")
			require.NoError(t, err)
			t.Run("unknown SSH host", func(t *testing.T) {
				known := filepath.Join(t.TempDir(), "known_hosts")
				require.NoError(t, os.WriteFile(known, nil, 0600))
				t.Setenv("SSH_KNOWN_HOSTS", known)
				_, err := g.Clone()
				require.ErrorContains(t, err, "key is unknown")
			})
			dir, err := g.Clone()
			require.NoError(t, err)
			require.NoError(t, g.Checkout())
			up, err := g.IsRemoteBranchUpToDate()
			require.NoError(t, err)
			require.True(t, up)
			name := filepath.Join(dir, "version")
			require.NoError(t, os.WriteFile(name, []byte("v1"), 0644))
			changed, err := g.GetChangedFiles(dir)
			require.NoError(t, err)
			require.Equal(t, []string{"version"}, changed)
			require.NoError(t, g.Add([]string{name}))
			require.NoError(t, g.Commit(t.Context(), "update version"))
			_, _, titles, err := g.PublishedChanges()
			require.NoError(t, err)
			require.Empty(t, titles, "local commits are not eligible for recovery")
			require.NoError(t, g.Checkout())
			base, head, err := g.PatchRange()
			require.NoError(t, err)
			require.Equal(t, seed.String(), base)
			require.NotEqual(t, base, head)
			require.Len(t, head, format.HexSize())
			reset, err := g.Push()
			require.NoError(t, err)
			require.False(t, reset)
			ref, err := remote.Reference(plumbing.NewBranchReferenceName(g.working), true)
			require.NoError(t, err)
			require.Equal(t, head, ref.Hash().String())
			publishedBase, publishedHead, titles, err := g.PublishedChanges()
			require.NoError(t, err)
			require.Equal(t, base, publishedBase)
			require.Equal(t, head, publishedHead)
			require.Equal(t, []string{"chore: update version"}, titles)
			other := *g
			other.Spec.Email = "other@example.com"
			_, _, titles, err = other.PublishedChanges()
			require.NoError(t, err)
			require.Empty(t, titles)

			// An unrelated upstream update must not hide a published review.
			require.NoError(t, os.WriteFile(filepath.Join(remoteDir, "upstream"), []byte("new"), 0600))
			_, err = w.Add("upstream")
			require.NoError(t, err)
			advanced, err := w.Commit("upstream", &git.CommitOptions{Author: &object.Signature{Name: "Alice", Email: "a@example.com", When: time.Now()}})
			require.NoError(t, err)
			require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, advanced)))
			_, err = g.Clone()
			require.NoError(t, err)
			publishedBase, publishedHead, titles, err = g.PublishedChanges()
			require.NoError(t, err)
			require.Equal(t, base, publishedBase)
			require.Equal(t, head, publishedHead)
			require.Equal(t, []string{"chore: update version"}, titles)
			require.NoError(t, w.Reset(&git.ResetOptions{Mode: git.HardReset, Commit: seed}))
			require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, seed)))
			_, err = g.Clone()
			require.NoError(t, err)

			// A shell target in diff mode can leave tracked files modified.
			require.NoError(t, os.WriteFile(name, []byte("rendered"), 0644))
			require.ErrorIs(t, g.Checkout(), git.ErrUnstagedChanges)
			managed := *g
			managed.temporary = true
			require.NoError(t, managed.Checkout())
			contents, err := os.ReadFile(name)
			require.NoError(t, err)
			require.Equal(t, "v1", string(contents))
			exists, err := g.IsRemoteWorkingBranchExist()
			require.NoError(t, err)
			require.True(t, exists)
			_, err = g.Clone()
			require.NoError(t, err)
			up, err = g.IsRemoteBranchUpToDate()
			require.NoError(t, err)
			require.True(t, up)
			cleaned, err := g.CleanWorkingBranch()
			require.NoError(t, err)
			require.False(t, cleaned)

			// A target branch update invalidates the old working branch.
			next, err := w.Commit("upstream", &git.CommitOptions{AllowEmptyCommits: true, Author: &object.Signature{Name: "Alice", Email: "a@example.com", When: time.Now()}})
			require.NoError(t, err)
			require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, next)))
			_, err = g.Clone()
			require.NoError(t, err)
			require.NoError(t, g.Checkout())
			require.NoFileExists(t, name)
			// A concurrent push after the fetch must invalidate the lease.
			require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(ref.Name(), seed)))
			_, err = g.Push()
			require.ErrorContains(t, err, "non-fast-forward")
			empty, err := g.WorkingBranchEmpty()
			require.NoError(t, err)
			require.False(t, empty)
			require.NoError(t, remote.Storer.SetReference(ref))
			reset, err = g.Push()
			require.NoError(t, err)
			require.True(t, reset)
			// Fresh remote commits must keep the review open even when local refs
			// still match their last fetched snapshot.
			localEmpty, err := remote.Reference(ref.Name(), true)
			require.NoError(t, err)
			require.NoError(t, remote.Storer.SetReference(ref))
			empty, err = g.WorkingBranchEmpty()
			require.NoError(t, err)
			require.False(t, empty)
			require.NoError(t, remote.Storer.SetReference(localEmpty))
			// Advance only the target while the working branch stays empty.
			require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, seed)))
			empty, err = g.WorkingBranchEmpty()
			require.NoError(t, err)
			require.False(t, empty)
			cleaned, err = g.CleanWorkingBranch()
			require.NoError(t, err)
			require.False(t, cleaned)
			require.NoError(t, remote.Storer.SetReference(plumbing.NewHashReference(plumbing.Main, next)))
			cleaned, err = g.CleanWorkingBranch()
			require.NoError(t, err)
			require.True(t, cleaned)
			exists, err = g.IsRemoteWorkingBranchExist()
			require.NoError(t, err)
			require.False(t, exists)
		})
	}
}
