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
// `git log --date-order from..to` does: newest committer date first, but never a parent
// before its children. It returns ErrTruncatedHistory when a shallow clone hides some of
// them, or hides whether "from" already contains some of them.
//
// "from" and "to" are commit hashes, or full reference names such as "refs/tags/v1.0.0".
func (g GoGit) CommitsBetween(workingDir, from, to string) ([]CommitSummary, error) {
	gitRepository, err := git.PlainOpen(workingDir)
	if err != nil {
		return nil, fmt.Errorf("opening %q git directory: %s", workingDir, err)
	}

	fromHash, err := resolveCommit(gitRepository, from)
	if err != nil {
		return nil, fmt.Errorf("resolving %q: %s", from, err)
	}
	toHash, err := resolveCommit(gitRepository, to)
	if err != nil {
		return nil, fmt.Errorf("resolving %q: %s", to, err)
	}

	commits, missing, err := ancestors(gitRepository, toHash, fromHash)
	if err != nil {
		return nil, fmt.Errorf("walking the history of %q: %s", to, err)
	}

	// The full history of "from" is only needed when some commits, fetched or not, may belong to it.
	if len(missing) > 0 || !allDescendFrom(fromHash, commits) {
		excluded, excludedMissing, err := ancestors(gitRepository, fromHash, plumbing.ZeroHash)
		if err != nil {
			return nil, fmt.Errorf("walking the history of %q: %s", from, err)
		}
		maps.DeleteFunc(commits, func(hash plumbing.Hash, _ *object.Commit) bool {
			return excluded[hash] != nil
		})
		if len(excludedMissing) > 0 && !allDescendFrom(fromHash, commits) {
			return nil, fmt.Errorf("%w of %q", ErrTruncatedHistory, from)
		}
		// A missing commit which "from" contains too wouldn't be listed anyway.
		for hash := range missing {
			if !excludedMissing[hash] {
				return nil, fmt.Errorf("%w of %q", ErrTruncatedHistory, to)
			}
		}
	}

	sorted := childrenFirst(commits, toHash)
	summaries := make([]CommitSummary, 0, len(sorted))
	for _, c := range sorted {
		summaries = append(summaries, CommitSummary{Hash: c.Hash.String(), Subject: commitSubject(c.Message)})
	}

	return summaries, nil
}

// resolveCommit returns the commit of a full reference name, or of any other revision.
func resolveCommit(gitRepository *git.Repository, revision string) (plumbing.Hash, error) {
	// ResolveRevision can't parse every valid reference name, "refs/tags/pkg@1.0.0" for example.
	if !strings.HasPrefix(revision, "refs/") {
		hash, err := gitRepository.ResolveRevision(plumbing.Revision(revision))
		if err != nil {
			return plumbing.ZeroHash, err
		}
		return *hash, nil
	}

	reference, err := gitRepository.Reference(plumbing.ReferenceName(revision), true)
	if err != nil {
		return plumbing.ZeroHash, err
	}

	// An annotated tag points to a commit, or to another annotated tag.
	hash := reference.Hash()
	for {
		tag, err := gitRepository.TagObject(hash)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			break
		}
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("getting tag object %q: %w", hash, err)
		}
		hash = tag.Target
	}

	// A tag may also point to a file or a directory.
	if _, err := gitRepository.CommitObject(hash); err != nil {
		return plumbing.ZeroHash, fmt.Errorf("getting commit %q: %w", hash, err)
	}
	return hash, nil
}

// ancestors returns start and every commit reachable from it without going through
// stop. missing holds the parents absent from a shallow clone.
func ancestors(gitRepository *git.Repository, start, stop plumbing.Hash) (found map[plumbing.Hash]*object.Commit, missing map[plumbing.Hash]bool, err error) {
	found = map[plumbing.Hash]*object.Commit{}
	missing = map[plumbing.Hash]bool{}
	pending := []plumbing.Hash{start}
	for len(pending) > 0 {
		hash := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if hash == stop || found[hash] != nil || missing[hash] {
			continue
		}

		commit, err := object.GetCommit(gitRepository.Storer, hash)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			missing[hash] = true
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("getting commit %q: %s", hash, err)
		}

		found[hash] = commit
		pending = append(pending, commit.ParentHashes...)
	}

	return found, missing, nil
}

// childrenFirst sorts commits by committer date, newest first, while keeping every commit
// before its parents: Git dates have a one second precision, and clocks may be wrong.
// Every commit must be reachable from tip through the others.
func childrenFirst(commits map[plumbing.Hash]*object.Commit, tip plumbing.Hash) []*object.Commit {
	if commits[tip] == nil {
		return nil
	}

	// children counts the children of each commit left to list.
	children := map[plumbing.Hash]int{}
	for _, commit := range commits {
		for _, parent := range commit.ParentHashes {
			children[parent]++
		}
	}

	sorted := make([]*object.Commit, 0, len(commits))
	// ready holds the commits whose children are all listed, newest committer date first.
	ready := []*object.Commit{commits[tip]}
	for len(ready) > 0 {
		commit := ready[0]
		ready = ready[1:]
		sorted = append(sorted, commit)

		for _, hash := range commit.ParentHashes {
			children[hash]--
			if parent := commits[hash]; parent != nil && children[hash] == 0 {
				ready = insertByCommitterTime(ready, parent)
			}
		}
	}

	return sorted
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
