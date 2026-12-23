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
		return gitlog.Changelog(nil, gt.spec.URL, tagName(tags, from), tagName(tags, to))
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
	from, to = tagName(tags, from), tagName(tags, to)

	commits, err := gitgeneric.GoGit{}.CommitsBetween(directory, tagRevision(tags, from), tagRevision(tags, to))
	if err != nil {
		log.Debugf("failed to list the commits from %q to %q: %s", from, to, err)
	}

	return gitlog.Changelog(commits, gt.spec.URL, from, to)
}

// tagRevision returns the full reference of a tag, as go-git resolves a short name that
// looks like a commit hash to that commit. Any other version is returned as is.
func tagRevision(tags []string, version string) string {
	if slices.Contains(tags, version) {
		return plumbing.NewTagReferenceName(version).String()
	}
	return version
}

// tagName returns the tag matching version, which the target may store without its "v" prefix.
func tagName(tags []string, version string) string {
	if slices.Contains(tags, version) {
		return version
	}
	for _, tag := range tags {
		if vprefix.Equal(tag, version) {
			return tag
		}
	}
	return version
}
