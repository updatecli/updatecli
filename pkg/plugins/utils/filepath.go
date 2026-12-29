package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// FindFilesMatchingPathPattern returns a list of files matching a file pattern.
// An empty list is returned when nothing matches, so that callers decide whether
// a pattern matching no file is an error or something to skip.
func FindFilesMatchingPathPattern(rootDir, filePathPattern string) ([]string, error) {

	if strings.HasPrefix(filePathPattern, "https://") ||
		strings.HasPrefix(filePathPattern, "http://") {

		log.Debugln("file path is an URL, skipping file search")

		return []string{filePathPattern}, nil
	}

	// A "manifest://" pattern would be matched against the checkout and find nothing.
	if pathresolver.IsManifestPath(filePathPattern) {
		return nil, fmt.Errorf("pattern %q is not supported: \"searchpattern\" does not accept %q paths",
			filePathPattern, pathresolver.ManifestPrefix)
	}

	filePathPattern = strings.TrimPrefix(filePathPattern, "file://")

	results := []string{}

	if rootDir == "" {
		var err error
		rootDir, err = os.Getwd()
		if err != nil {
			return []string{}, fmt.Errorf("unable to get current working directory: %s", err)
		}
	}

	// an absolute pattern is matched against absolute paths and returns them as-is;
	// walk from its static prefix so a pattern like "/srv/*/app.yaml" still works
	absPattern := filepath.IsAbs(filePathPattern)
	if absPattern {
		rootDir = staticPrefixDir(filePathPattern)
	}

	err := filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			log.Errorf("\n%s File %s: %s\n", result.FAILURE, path, err)
			return fmt.Errorf("unable to walk %q: %s", path, err)
		}

		if info.Mode().IsRegular() {
			relPath, err := filepath.Rel(rootDir, path)
			if err != nil {
				return fmt.Errorf("unable to get relative path of %q: %s", path, err)
			}

			candidate := relPath
			if absPattern {
				candidate = path
			}
			match, err := filepath.Match(filePathPattern, candidate)
			if err != nil {
				return fmt.Errorf("unable to match %q: %s", filePathPattern, err)
			}
			if match {
				results = append(results, candidate)
			}
		}
		return nil
	})

	if err != nil {
		return []string{}, fmt.Errorf("unable to walk %q: %s", rootDir, err)
	}

	log.Debugf("Found %d files matching %q", len(results), filePathPattern)

	return results, nil

}

// staticPrefixDir returns the longest leading directory of pattern without glob meta characters.
func staticPrefixDir(pattern string) string {
	dir := filepath.Dir(pattern)
	for strings.ContainsAny(dir, "*?[\\") {
		parent := filepath.Dir(dir)
		if parent == dir || parent == string(filepath.Separator) {
			// meta in the first segment: keep the literal dir so Walk errors
			// instead of scanning the whole filesystem
			return filepath.Dir(pattern)
		}
		dir = parent
	}
	return dir
}
