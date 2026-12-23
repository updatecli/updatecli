package gitgeneric

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/updatecli/updatecli/pkg/core/log"
)

// ErrNoCommitFound is returned when the history of a branch ends without any
// commit accepted by the caller's matcher.
var ErrNoCommitFound = errors.New("no commit found")

// ErrTruncatedHistory reports a history which ended on a commit whose parents were
// never fetched, as a shallow clone does. It accompanies ErrNoCommitFound so that a
// caller can tell "this branch has no matching commit" from "the commits which could
// have matched were never fetched".
var ErrTruncatedHistory = errors.New("truncated history")

// DatedCommit represents a git commit with its committer date.
type DatedCommit struct {
	When time.Time
	Hash string
}

// resolveBranchHash returns the hash referenced by a local or remote branch.
// An empty branch resolves the repository HEAD.
func resolveBranchHash(gitRepository *git.Repository, branch string) (plumbing.Hash, error) {
	if branch == "" {
		head, err := gitRepository.Head()
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("getting HEAD: %s", err)
		}
		return head.Hash(), nil
	}

	references := []plumbing.ReferenceName{
		plumbing.NewBranchReferenceName(branch),
		plumbing.NewRemoteReferenceName(DefaultRemoteReferenceName, branch),
	}
	for _, referenceName := range references {
		reference, err := gitRepository.Reference(referenceName, true)
		if err == nil {
			return reference.Hash(), nil
		}
		if err != plumbing.ErrReferenceNotFound {
			return plumbing.ZeroHash, fmt.Errorf("getting branch %q: %s", branch, err)
		}
	}

	return plumbing.ZeroHash, fmt.Errorf("branch %q not found", branch)
}

// insertByCommitterTime inserts a commit into a list kept ordered by committer date,
// newest first.
func insertByCommitterTime(commits []*object.Commit, commit *object.Commit) []*object.Commit {
	index := sort.Search(len(commits), func(i int) bool {
		return commits[i].Committer.When.Before(commit.Committer.When)
	})

	commits = append(commits, nil)
	copy(commits[index+1:], commits[index:])
	commits[index] = commit

	return commits
}

/*
SearchCommit walks the history of a branch, newest committer date first, and returns
the first commit accepted by match.

The walk is lazy: it only loads the parents of the commits it visits, so a branch whose
tip already matches costs a single commit object rather than a full history read.

The history is walked by committer date rather than by the depth-first order which
go-git traverses by default: on a history containing merges, a depth-first walk yields
commits of a side branch before more recent ones of the mainline, so stopping on the
first match would not return the newest matching commit.

The history of a shallow repository ends on a commit whose parents were never fetched.
That truncation is indistinguishable from the end of a complete history here, so the
walk stops and reports ErrNoCommitFound wrapping ErrTruncatedHistory, leaving the
caller to explain it. Note that the boundary commit itself is matched before its
missing parents are looked up, which is why the walk is driven here rather than
through Repository.Log: the go-git iterators load the parents of a commit before
handing it over, so they would drop the oldest commit of a shallow clone.
*/
func (g GoGit) SearchCommit(workingDir, branch string, match func(when time.Time) bool) (DatedCommit, error) {
	gitRepository, err := git.PlainOpen(workingDir)
	if err != nil {
		return DatedCommit{}, fmt.Errorf("opening %q git directory: %s", workingDir, err)
	}

	hash, err := resolveBranchHash(gitRepository, branch)
	if err != nil {
		return DatedCommit{}, err
	}

	tip, err := object.GetCommit(gitRepository.Storer, hash)
	if err != nil {
		return DatedCommit{}, fmt.Errorf("getting commit %q: %s", hash, err)
	}

	// pending holds the commits left to visit, newest committer date first.
	pending := []*object.Commit{tip}
	seen := map[plumbing.Hash]bool{tip.Hash: true}
	truncated := false

	for len(pending) > 0 {
		commit := pending[0]
		pending = pending[1:]

		if match(commit.Committer.When) {
			return DatedCommit{
				Hash: commit.Hash.String(),
				When: commit.Committer.When,
			}, nil
		}

		log.Debugf("ignoring commit %q, dated %s, as rejected by the commit filter",
			commit.Hash.String(), commit.Committer.When)

		for _, parentHash := range commit.ParentHashes {
			if seen[parentHash] {
				continue
			}

			parent, err := object.GetCommit(gitRepository.Storer, parentHash)
			if err != nil {
				/*
					A missing parent means the history is truncated, which a shallow clone
					does on purpose, so this branch of the walk ends here instead of
					failing the whole lookup.
				*/
				if errors.Is(err, plumbing.ErrObjectNotFound) {
					log.Debugf("history of %q in %q is truncated at commit %q",
						branch, workingDir, commit.Hash.String())
					truncated = true
					continue
				}

				return DatedCommit{}, fmt.Errorf("getting commit %q: %s", parentHash, err)
			}

			seen[parentHash] = true
			pending = insertByCommitterTime(pending, parent)
		}
	}

	if truncated {
		return DatedCommit{}, fmt.Errorf("%w in the %w of %q", ErrNoCommitFound, ErrTruncatedHistory, branch)
	}

	return DatedCommit{}, fmt.Errorf("%w in the history of %q", ErrNoCommitFound, branch)
}

// CommitSummary is a commit hash with the first line of its message.
type CommitSummary struct {
	Hash    string
	Subject string
}

// CommitsBetween returns the commits reachable from "to" but not from "from", as
// `git log from..to` does, newest committer date first. It returns ErrTruncatedHistory
// when a shallow clone hides whether "from" already contains some of them.
func (g GoGit) CommitsBetween(workingDir, from, to string) ([]CommitSummary, error) {
	gitRepository, err := git.PlainOpen(workingDir)
	if err != nil {
		return nil, fmt.Errorf("opening %q git directory: %s", workingDir, err)
	}

	fromHash, err := gitRepository.ResolveRevision(plumbing.Revision(from))
	if err != nil {
		return nil, fmt.Errorf("resolving %q: %s", from, err)
	}
	toHash, err := gitRepository.ResolveRevision(plumbing.Revision(to))
	if err != nil {
		return nil, fmt.Errorf("resolving %q: %s", to, err)
	}

	commits, _, err := ancestors(gitRepository, *toHash, *fromHash)
	if err != nil {
		return nil, fmt.Errorf("walking the history of %q: %s", to, err)
	}

	// The full history of "from" is only needed when some commits may belong to it.
	if !allDescendFrom(*fromHash, commits) {
		excluded, truncated, err := ancestors(gitRepository, *fromHash, plumbing.ZeroHash)
		if err != nil {
			return nil, fmt.Errorf("walking the history of %q: %s", from, err)
		}
		maps.DeleteFunc(commits, func(hash plumbing.Hash, _ *object.Commit) bool {
			return excluded[hash] != nil
		})
		if truncated && !allDescendFrom(*fromHash, commits) {
			return nil, fmt.Errorf("%w of %q", ErrTruncatedHistory, from)
		}
	}

	sorted := slices.SortedFunc(maps.Values(commits), func(a, b *object.Commit) int {
		if c := b.Committer.When.Compare(a.Committer.When); c != 0 {
			return c
		}
		return strings.Compare(a.Hash.String(), b.Hash.String())
	})

	summaries := make([]CommitSummary, 0, len(sorted))
	for _, c := range sorted {
		summaries = append(summaries, CommitSummary{Hash: c.Hash.String(), Subject: commitSubject(c.Message)})
	}

	return summaries, nil
}

// ancestors returns start and every commit reachable from it without going through
// stop. truncated reports parents missing from a shallow clone.
func ancestors(gitRepository *git.Repository, start, stop plumbing.Hash) (found map[plumbing.Hash]*object.Commit, truncated bool, err error) {
	found = map[plumbing.Hash]*object.Commit{}
	pending := []plumbing.Hash{start}
	for len(pending) > 0 {
		hash := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if hash == stop || found[hash] != nil {
			continue
		}

		commit, err := object.GetCommit(gitRepository.Storer, hash)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			truncated = true
			continue
		}
		if err != nil {
			return nil, false, fmt.Errorf("getting commit %q: %s", hash, err)
		}

		found[hash] = commit
		pending = append(pending, commit.ParentHashes...)
	}

	return found, truncated, nil
}

// allDescendFrom reports whether base is an ancestor of every commit, which proves
// that base contains none of them. As history has no cycle, it is enough that each
// commit has a parent which is base or another commit of the list.
func allDescendFrom(base plumbing.Hash, commits map[plumbing.Hash]*object.Commit) bool {
	for _, commit := range commits {
		if !slices.ContainsFunc(commit.ParentHashes, func(parent plumbing.Hash) bool {
			return parent == base || commits[parent] != nil
		}) {
			return false
		}
	}
	return true
}

func commitSubject(message string) string {
	subject, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	return subject
}
