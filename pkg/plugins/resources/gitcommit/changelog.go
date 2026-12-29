package gitcommit

import (
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/gitlog"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

// Changelog lists the commits between two commit hashes of the repository set by "url".
func (gc *GitCommit) Changelog(from, to string) *result.Changelogs {
	// Changelog runs on a fresh resource, so only "url" says where the repository is.
	// The target may store an abbreviated hash.
	if gc.spec.URL == "" || from == "" || to == "" || strings.HasPrefix(to, from) {
		return nil
	}
	// Some targets don't know their previous version, and report "unknown" for example.
	if !gitlog.IsCommitHash(from) || !gitlog.IsCommitHash(to) {
		log.Debugf("no changelog, %q or %q is not a commit hash", from, to)
		return nil
	}

	g, err := gc.scm()
	if err != nil {
		log.Debugf("no changelog: %s", err)
		return nil
	}

	// The source already cloned the repository. Cloning again would reset the commits
	// that a target sharing the clone didn't push yet.
	commits, err := gitgeneric.GoGit{}.CommitsBetween(g.GetDirectory(), from, to)
	if err != nil {
		log.Debugf("failed to list the commits from %q to %q: %s", from, to, err)
	}

	return gitlog.Changelog(commits, gc.spec.URL, from, to)
}
