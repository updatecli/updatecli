// Package gitlog builds a changelog from the commits between two revisions of a Git repository.
package gitlog

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	packageurl "github.com/package-url/packageurl-go"
	"github.com/updatecli/updatecli/pkg/core/purl"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

const (
	// maxCommits is the number of commits listed before the rest is summarized.
	maxCommits = 50
)

var (
	// commitHash matches a commit hash, abbreviated to seven characters at least as Git does.
	commitHash = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
)

// IsCommitHash reports whether version looks like a commit hash. Shorter hexadecimal
// values, such as the version "398", would match an unrelated commit by accident.
func IsCommitHash(version string) bool {
	return commitHash.MatchString(version)
}

// Changelog lists commits, newest first, whatever the forge. It also links to the page
// comparing from and to when the repository is on github.com, gitlab.com, codeberg.org or
// gitea.com, as the host of a self-hosted forge doesn't tell which software it runs.
// It returns nil when there is neither.
//
// The caller must check that from and to are revisions of the repository, as a target
// may report any text as its previous version, such as "unknown".
func Changelog(commits []gitgeneric.CommitSummary, repoURL, from, to string) *result.Changelogs {
	var lines []string
	for i, commit := range commits {
		if i == maxCommits {
			lines = append(lines, fmt.Sprintf("... and %d more commits", len(commits)-i))
			break
		}
		lines = append(lines, fmt.Sprintf("%.7s %s", commit.Hash, commit.Subject))
	}

	link := compareURL(repoURL, from, to)
	if link != "" {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		// Pull request bodies only show Title and Body, so put the link there too.
		lines = append(lines, "Compare: "+link)
	}

	if len(lines) == 0 {
		return nil
	}

	return &result.Changelogs{{
		Title: to,
		Body:  strings.Join(lines, "\n"),
		URL:   link,
	}}
}

// compareURL returns the web page comparing two revisions of a repository, or an empty
// string when its forge is unknown.
func compareURL(repoURL, from, to string) string {
	// A name Git forbids could point elsewhere: GitHub reads "owner:branch" as another repository.
	for _, r := range []string{from, to} {
		if plumbing.NewTagReferenceName(r).Validate() != nil {
			return ""
		}
	}

	from, to = (&url.URL{Path: from}).EscapedPath(), (&url.URL{Path: to}).EscapedPath()

	// The purl parser already handles every git url form and drops credentials.
	rawPurl, err := purl.FromRepoURL(repoURL)
	if err != nil {
		return ""
	}
	p, err := packageurl.FromString(rawPurl)
	if err != nil {
		return ""
	}

	switch p.Type {
	case packageurl.TypeGithub:
		return fmt.Sprintf("https://github.com/%s/%s/compare/%s...%s", p.Namespace, p.Name, from, to)
	case packageurl.TypeGitlab:
		return fmt.Sprintf("https://gitlab.com/%s/%s/-/compare/%s...%s", p.Namespace, p.Name, from, to)
	}

	// The other forges have no purl type, only the url of the repository.
	repo, err := url.Parse(strings.TrimPrefix(p.Qualifiers.Map()[purl.QualifierVCSURL], "git+"))
	if err != nil {
		return ""
	}
	switch repo.Host {
	case "codeberg.org", "gitea.com":
		return fmt.Sprintf("https://%s%s/compare/%s...%s", repo.Host, repo.EscapedPath(), from, to)
	}

	return ""
}
