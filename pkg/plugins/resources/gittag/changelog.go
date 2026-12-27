package gittag

import (
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/gitlog"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/vprefix"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

// Changelog lists the commits between two tags of the repository set by "url".
// With "lsremote", nothing is cloned, so it only links to the comparison page.
func (gt *GitTag) Changelog(from, to string) *result.Changelogs {
	// Changelog runs on a fresh resource, so only "url" says where the repository is.
	if gt.spec.URL == "" || from == "" || to == "" || vprefix.Equal(from, to) {
		return nil
	}
	// The target may store an abbreviated hash.
	if gt.spec.Key == keyHash && strings.HasPrefix(to, from) {
		return nil
	}

	if gt.lsRemote {
		// Don't list the tags of a forge without a comparison page.
		if gitlog.Changelog(nil, gt.spec.URL, from, to) == nil {
			return nil
		}
		tags, _, err := gt.listRemoteURLTags()
		if err != nil {
			log.Debugf("no changelog, failed to list the tags of %q", redact.URL(gt.spec.URL))
			return nil
		}
		from, _, fromFound := gt.findRevision(tags, from)
		to, _, toFound := gt.findRevision(tags, to)
		if !fromFound || !toFound {
			log.Debugf("no changelog, %q or %q is not a tag of %q", from, to, redact.URL(gt.spec.URL))
			return nil
		}
		return gitlog.Changelog(nil, gt.spec.URL, from, to)
	}

	g, err := gt.scm()
	if err != nil {
		log.Debugf("no changelog: %s", err)
		return nil
	}

	// The source already cloned the repository. Cloning again would reset the commits
	// that a target sharing the clone didn't push yet.
	directory := g.GetDirectory()

	tags, err := gitgeneric.GoGit{}.TagNames(directory)
	if err != nil {
		log.Debugf("failed to list the tags of %q for the changelog: %s", redact.URL(gt.spec.URL), err)
	}
	from, fromRevision, fromFound := gt.findRevision(tags, from)
	to, toRevision, toFound := gt.findRevision(tags, to)
	if !fromFound || !toFound {
		log.Debugf("no changelog, %q or %q is not a tag of %q", from, to, redact.URL(gt.spec.URL))
		return nil
	}

	commits, err := gitgeneric.GoGit{}.CommitsBetween(directory, fromRevision, toRevision)
	if err != nil {
		log.Debugf("failed to list the commits from %q to %q: %s", from, to, err)
	}

	return gitlog.Changelog(commits, gt.spec.URL, from, to)
}

// findRevision returns the name to show for version, and the revision to resolve it with.
// A version is a tag, which the target may store without its "v" prefix, or a commit hash
// when "key" is "hash". Anything else is not found, such as the "unknown" reported by a
// target which can't read its previous version: go-git would resolve "398" to any commit
// whose hash starts with it.
func (gt *GitTag) findRevision(tags []string, version string) (name, revision string, found bool) {
	index := slices.Index(tags, version)
	if index == -1 {
		index = slices.IndexFunc(tags, func(tag string) bool { return vprefix.Equal(tag, version) })
	}
	if index != -1 {
		// go-git resolves a short name that looks like a commit hash to that commit.
		return tags[index], plumbing.NewTagReferenceName(tags[index]).String(), true
	}

	return version, version, gt.spec.Key == keyHash && gitlog.IsCommitHash(version)
}
