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
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/stretchr/testify/require"
)

func TestSignedRecoveryChecksEveryCommit(t *testing.T) {
	dir := t.TempDir()
	g, err := New(map[string]any{"owner": "alice.tngl.sh", "repository": "project", "directory": dir}, "test")
	require.NoError(t, err)
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	defer r.Close()
	_, err = r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{g.GetURL()}})
	require.NoError(t, err)
	commit := func(text string) plumbing.Hash {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte(text), 0600))
		require.NoError(t, g.Add([]string{"version"}))
		require.NoError(t, g.Commit(t.Context(), text))
		h, err := r.Head()
		require.NoError(t, err)
		return h.Hash()
	}
	base := commit("base")
	unsigned := commit("first change")
	key, err := openpgp.NewEntity("Updatecli", "", "bot@example.com", nil)
	require.NoError(t, err)
	var ring strings.Builder
	w, err := armor.Encode(&ring, openpgp.PrivateKeyType, nil)
	require.NoError(t, err)
	require.NoError(t, key.SerializePrivate(w, nil))
	require.NoError(t, w.Close())
	g.Spec.GPG.SigningKey = ring.String()
	signed := commit("second change")
	setRef := func(name plumbing.ReferenceName, hash plumbing.Hash) {
		t.Helper()
		require.NoError(t, r.Storer.SetReference(plumbing.NewHashReference(name, hash)))
	}
	setRef(plumbing.NewBranchReferenceName(g.working), signed)
	setRef(tracking(g.working), signed)
	setRef(tracking(g.Spec.Branch), unsigned)
	_, head, _, err := g.PublishedChanges()
	require.NoError(t, err)
	require.Equal(t, signed.String(), head)
	setRef(tracking(g.Spec.Branch), base)
	_, head, _, err = g.PublishedChanges()
	require.ErrorContains(t, err, unsigned.String())
	require.Empty(t, head)
}
