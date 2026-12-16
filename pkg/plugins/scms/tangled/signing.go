package tangled

import (
	"bytes"
	"context"
	"io"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/storage"
)

// go-git v6 consults global and system signing defaults during Commit.
// Scope the override to a copy of the repository so the original storage
// remains available for Close and no Git configuration is written.
func commitWorktree(repo git.Repository) (*git.Worktree, error) {
	repo.Storer = commitStorage{repo.Storer}
	return repo.Worktree()
}

type commitStorage struct{ storage.Storer }

func (s commitStorage) Config() (*config.Config, error) {
	cfg, err := s.Storer.Config()
	if err != nil {
		return nil, err
	}
	local := *cfg
	if !local.Commit.GpgSign.IsSet() {
		local.Commit.GpgSign = config.OptBoolFalse
	}
	return &local, nil
}

type gpgSigner struct{ key *openpgp.Entity }

func (s gpgSigner) Sign(_ context.Context, message io.Reader) ([]byte, error) {
	var signature bytes.Buffer
	if err := openpgp.ArmoredDetachSign(&signature, s.key, message, nil); err != nil {
		return nil, err
	}
	return signature.Bytes(), nil
}
