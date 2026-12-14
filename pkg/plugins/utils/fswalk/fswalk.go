// Package fswalk walks file trees for autodiscovery crawlers.
package fswalk

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/updatecli/updatecli/pkg/core/log"
)

// Func is the function called for each file or directory visited by WalkDir.
// It behaves like fs.WalkDirFunc, except that it is never called with an error:
// WalkDir handles them.
type Func func(path string, d fs.DirEntry) error

// WalkDir walks the file tree rooted at root, like filepath.WalkDir.
// A file or directory below root that cannot be read for lack of permission
// is skipped with a warning instead of stopping the walk.
// Any other error, and a root that cannot be read, still stops it.
func WalkDir(root string, fn Func) error {
	return filepath.WalkDir(root, SkipUnreadable(root, fn))
}

// SkipUnreadable wraps fn into an fs.WalkDirFunc, for filepath.WalkDir or fs.WalkDir
// walking from root, that skips what cannot be read for lack of permission.
// See WalkDir.
func SkipUnreadable(root string, fn Func) fs.WalkDirFunc {
	return func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path != root && errors.Is(err, fs.ErrPermission) {
				log.Warningf("skipping %q: %v", path, err)
				return nil
			}
			return err
		}
		return fn(path, d)
	}
}
