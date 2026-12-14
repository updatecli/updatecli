package gitgeneric

import (
	"os"
	"path/filepath"
)

// RepositoryRoot returns the top directory of the git repository holding dir, an absolute
// path: the first directory, from dir upward, holding a ".git" entry. A worktree or
// submodule has a ".git" file rather than a directory, so the type of the entry is not
// checked.
//
// The search stops below the user's home directory and the filesystem root. A git
// repository there, such as one tracking dotfiles, would hold nearly everything, so a
// directory above no other repository reports none.
//
// The home directory is compared by file identity rather than by path, so that it is
// recognized when reached through a symlink, while the returned root keeps the spelling of
// dir, so callers can compare it with paths spelled the same way.
func RepositoryRoot(dir string) (string, bool) {
	var homeInfo os.FileInfo
	if homeDir, err := os.UserHomeDir(); err == nil {
		homeInfo, _ = os.Stat(homeDir)
	}

	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}

		if homeInfo != nil {
			if dirInfo, err := os.Stat(dir); err == nil && os.SameFile(dirInfo, homeInfo) {
				return "", false
			}
		}

		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}

		dir = parent
	}
}
