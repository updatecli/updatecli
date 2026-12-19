package tangled

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/stretchr/testify/require"
)

func TestCommitSigning(t *testing.T) {
	global := filepath.Join(t.TempDir(), "gitconfig")
	settings := []byte("[commit]\n\tgpgSign = true\n")
	require.NoError(t, os.WriteFile(global, settings, 0600))
	t.Setenv("GIT_CONFIG_GLOBAL", global)

	dir := t.TempDir()
	spec := map[string]any{"owner": "alice.tngl.sh", "repository": "project", "directory": dir}
	g, err := New(spec, "test")
	require.NoError(t, err)
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	defer r.Close()
	_, err = r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{g.GetURL()}})
	require.NoError(t, err)
	local := filepath.Join(dir, ".git", "config")
	cfg, err := r.Config()
	require.NoError(t, err)
	cfg.Commit.GpgSign = config.OptBoolTrue
	require.NoError(t, r.SetConfig(cfg))
	before, err := os.ReadFile(local)
	require.NoError(t, err)

	commit := func(version string) *object.Commit {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte(version), 0600))
		require.NoError(t, g.Add([]string{"version"}))
		require.NoError(t, g.Commit(t.Context(), "update to "+version))
		head, err := r.Head()
		require.NoError(t, err)
		c, err := r.CommitObject(head.Hash())
		require.NoError(t, err)
		return c
	}

	require.Empty(t, commit("v1").Signature)
	key, err := openpgp.NewEntity("Updatecli", "", "bot@example.com", nil)
	require.NoError(t, err)
	var buf strings.Builder
	writer, err := armor.Encode(&buf, openpgp.PrivateKeyType, nil)
	require.NoError(t, err)
	require.NoError(t, key.SerializePrivate(writer, nil))
	require.NoError(t, writer.Close())
	spec["gpg"] = map[string]any{"signingkey": buf.String()}
	g, err = New(spec, "test")
	require.NoError(t, err)
	_, err = commit("v2").Verify(buf.String())
	require.NoError(t, err)

	after, err := os.ReadFile(local)
	require.NoError(t, err)
	require.Equal(t, before, after)
	after, err = os.ReadFile(global)
	require.NoError(t, err)
	require.Equal(t, settings, after)

	buf.Reset()
	writer, err = armor.Encode(&buf, openpgp.PublicKeyType, nil)
	require.NoError(t, err)
	require.NoError(t, key.Serialize(writer))
	require.NoError(t, writer.Close())
	g.Spec.GPG.SigningKey = buf.String()
	require.ErrorContains(t, g.Commit(t.Context(), "invalid key"), "does not have a private key")
}

func TestCommitRejectsEmptyGPGKeyRing(t *testing.T) {
	dir := t.TempDir()
	g, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "directory": dir,
		"gpg": map[string]any{"signingkey": "-----BEGIN PGP PRIVATE KEY BLOCK-----\n\n-----END PGP PRIVATE KEY BLOCK-----\n"}}, "test")
	require.NoError(t, err)
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	defer r.Close()
	_, err = r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{g.GetURL()}})
	require.NoError(t, err)
	require.NotPanics(t, func() { err = g.Commit(t.Context(), "invalid") })
	require.ErrorContains(t, err, "signing key")
}

func TestEncryptedSigningSubkey(t *testing.T) {
	key, err := openpgp.NewEntity("Updatecli", "", "bot@example.com", nil)
	require.NoError(t, err)
	require.NoError(t, key.AddSigningSubkey(nil))
	require.NoError(t, key.EncryptPrivateKeys([]byte("secret"), nil))
	var buf strings.Builder
	writer, err := armor.Encode(&buf, openpgp.PrivateKeyType, nil)
	require.NoError(t, err)
	require.NoError(t, key.SerializePrivateWithoutSigning(writer, nil))
	require.NoError(t, writer.Close())
	dir := t.TempDir()
	g, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "directory": dir,
		"gpg": map[string]any{"signingkey": buf.String(), "passphrase": "secret"}}, "test")
	require.NoError(t, err)
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	defer r.Close()
	_, err = r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{g.GetURL()}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte("v1"), 0600))
	require.NoError(t, g.Add([]string{"version"}))
	require.NoError(t, g.Commit(t.Context(), "signed"))
	head, err := r.Head()
	require.NoError(t, err)
	commit, err := r.CommitObject(head.Hash())
	require.NoError(t, err)
	_, err = commit.Verify(buf.String())
	require.NoError(t, err)
}
