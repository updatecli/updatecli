package gitgeneric

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetCommitHash(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	worktree, err := repository.Worktree()
	require.NoError(t, err)

	commit := func(content, message string) plumbing.Hash {
		require.NoError(t, os.WriteFile(directory+"/file.txt", []byte(content), 0o600))
		_, err = worktree.Add("file.txt")
		require.NoError(t, err)
		hash, commitErr := worktree.Commit(message, &git.CommitOptions{
			Author: &object.Signature{
				Name:  "Updatecli Test",
				Email: "test@updatecli.io",
				When:  time.Now(),
			},
		})
		require.NoError(t, commitErr)
		return hash
	}

	mainHash := commit("main", "main commit")
	featureReference := plumbing.NewHashReference(plumbing.NewBranchReferenceName("feature"), mainHash)
	require.NoError(t, repository.Storer.SetReference(featureReference))
	require.NoError(t, worktree.Checkout(&git.CheckoutOptions{Branch: featureReference.Name()}))
	featureHash := commit("feature", "feature commit")

	remoteReference := plumbing.NewHashReference(
		plumbing.NewRemoteReferenceName(DefaultRemoteReferenceName, "remote-only"),
		featureHash,
	)
	require.NoError(t, repository.Storer.SetReference(remoteReference))

	handler := GoGit{}
	tests := []struct {
		name       string
		branch     string
		want       string
		wantErr    string
		workingDir string
	}{
		{name: "current HEAD", want: featureHash.String(), workingDir: directory},
		{name: "local branch", branch: "master", want: mainHash.String(), workingDir: directory},
		{name: "remote branch", branch: "remote-only", want: featureHash.String(), workingDir: directory},
		{name: "missing branch", branch: "missing", wantErr: `branch "missing" not found`, workingDir: directory},
		{name: "invalid repository", branch: "master", wantErr: "opening", workingDir: directory + "/missing"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := handler.GetCommitHash(tt.workingDir, tt.branch)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIsCommitExist(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	worktree, err := repository.Worktree()
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(directory+"/file.txt", []byte("content"), 0o600))
	_, err = worktree.Add("file.txt")
	require.NoError(t, err)
	hash, err := worktree.Commit("initial commit", &git.CommitOptions{
		Author: &object.Signature{
			Name:  "Updatecli Test",
			Email: "test@updatecli.io",
			When:  time.Now(),
		},
	})
	require.NoError(t, err)

	handler := GoGit{}
	tests := []struct {
		name       string
		commit     string
		want       bool
		wantErr    string
		workingDir string
	}{
		{name: "full hash", commit: hash.String(), want: true, workingDir: directory},
		{name: "abbreviated hash", commit: hash.String()[:7], want: true, workingDir: directory},
		{name: "missing commit", commit: "0123456789012345678901234567890123456789", workingDir: directory},
		{name: "unknown revision", commit: "not-a-commit", workingDir: directory},
		{name: "invalid repository", commit: hash.String(), wantErr: "opening", workingDir: directory + "/missing"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := handler.IsCommitExist(tt.workingDir, tt.commit)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// commitDaysAgo builds the committer date of a commit created n days ago.
func commitDaysAgo(n int) time.Time {
	return time.Now().Add(-time.Duration(n) * 24 * time.Hour)
}

// olderThan builds a matcher accepting the commits which are at least n days old.
func olderThan(n int) func(time.Time) bool {
	return func(when time.Time) bool {
		return when.Before(commitDaysAgo(n))
	}
}

func TestSearchCommit(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	worktree, err := repository.Worktree()
	require.NoError(t, err)

	commit := func(content, message string, when time.Time) plumbing.Hash {
		require.NoError(t, os.WriteFile(directory+"/file.txt", []byte(content), 0o600))
		_, err = worktree.Add("file.txt")
		require.NoError(t, err)
		hash, commitErr := worktree.Commit(message, &git.CommitOptions{
			AllowEmptyCommits: true,
			Author: &object.Signature{
				Name:  "Updatecli Test",
				Email: "test@updatecli.io",
				When:  when,
			},
		})
		require.NoError(t, commitErr)
		return hash
	}

	/*
		A history with a merge, so that the walk order is actually exercised:

		  master  30d --- 10d ------------- merge (0d)
		                     \             /
		  feature             `--- 5d ----'

		A depth-first walk reaches the 5 days old feature commit before the 10 days old
		master one, so a matcher accepting anything older than 3 days only returns the
		right commit when the history is walked by committer time.
	*/
	oldest := commit("oldest", "oldest commit", commitDaysAgo(30))
	mainline := commit("mainline", "mainline commit", commitDaysAgo(10))

	featureReference := plumbing.NewHashReference(plumbing.NewBranchReferenceName("feature"), mainline)
	require.NoError(t, repository.Storer.SetReference(featureReference))
	require.NoError(t, worktree.Checkout(&git.CheckoutOptions{Branch: featureReference.Name()}))
	feature := commit("feature", "feature commit", commitDaysAgo(5))

	require.NoError(t, worktree.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName("master")}))
	merge := commit("merge", "merge commit", commitDaysAgo(0))
	mergeCommit, err := repository.CommitObject(merge)
	require.NoError(t, err)
	mergeCommit.ParentHashes = []plumbing.Hash{mainline, feature}
	mergeObject := repository.Storer.NewEncodedObject()
	require.NoError(t, mergeCommit.Encode(mergeObject))
	merge, err = repository.Storer.SetEncodedObject(mergeObject)
	require.NoError(t, err)
	require.NoError(t, repository.Storer.SetReference(
		plumbing.NewHashReference(plumbing.NewBranchReferenceName("master"), merge)))
	require.NoError(t, worktree.Reset(&git.ResetOptions{Commit: merge, Mode: git.HardReset}))

	remoteReference := plumbing.NewHashReference(
		plumbing.NewRemoteReferenceName(DefaultRemoteReferenceName, "remote-only"),
		mainline,
	)
	require.NoError(t, repository.Storer.SetReference(remoteReference))

	handler := GoGit{}

	t.Run("a matching tip stops the walk immediately", func(t *testing.T) {
		visited := 0
		got, err := handler.SearchCommit(directory, "", func(time.Time) bool {
			visited++
			return true
		})
		require.NoError(t, err)
		assert.Equal(t, merge.String(), got.Hash)
		// The laziness of the walk is the point: a matching tip must cost one commit.
		assert.Equal(t, 1, visited)
	})

	t.Run("the newest matching commit wins across a merge", func(t *testing.T) {
		got, err := handler.SearchCommit(directory, "", olderThan(3))
		require.NoError(t, err)
		assert.Equal(t, feature.String(), got.Hash)
	})

	t.Run("the history is walked by committer time, not depth first", func(t *testing.T) {
		got, err := handler.SearchCommit(directory, "", olderThan(7))
		require.NoError(t, err)
		assert.Equal(t, mainline.String(), got.Hash)
	})

	t.Run("the oldest commit is reachable", func(t *testing.T) {
		got, err := handler.SearchCommit(directory, "", olderThan(20))
		require.NoError(t, err)
		assert.Equal(t, oldest.String(), got.Hash)
		// The committer date is what the matcher was given.
		assert.WithinDuration(t, commitDaysAgo(30), got.When, time.Minute)
	})

	t.Run("an exhausted history reports no commit found", func(t *testing.T) {
		_, err := handler.SearchCommit(directory, "", olderThan(365))
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrNoCommitFound)
	})

	t.Run("a local branch is resolved", func(t *testing.T) {
		got, err := handler.SearchCommit(directory, "feature", func(time.Time) bool { return true })
		require.NoError(t, err)
		assert.Equal(t, feature.String(), got.Hash)
	})

	t.Run("a remote branch is resolved", func(t *testing.T) {
		got, err := handler.SearchCommit(directory, "remote-only", func(time.Time) bool { return true })
		require.NoError(t, err)
		assert.Equal(t, mainline.String(), got.Hash)
	})

	t.Run("a missing branch errors", func(t *testing.T) {
		_, err := handler.SearchCommit(directory, "missing", func(time.Time) bool { return true })
		require.Error(t, err)
		assert.Contains(t, err.Error(), `branch "missing" not found`)
	})

	t.Run("an invalid repository errors", func(t *testing.T) {
		_, err := handler.SearchCommit(directory+"/missing", "", func(time.Time) bool { return true })
		require.Error(t, err)
		assert.Contains(t, err.Error(), "opening")
	})
}

// TestSearchCommitTruncatedHistory covers the boundary of a shallow repository, whose
// oldest commit references parents which were never fetched.
func TestSearchCommitTruncatedHistory(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	worktree, err := repository.Worktree()
	require.NoError(t, err)

	commit := func(content, message string, when time.Time) plumbing.Hash {
		require.NoError(t, os.WriteFile(directory+"/file.txt", []byte(content), 0o600))
		_, err = worktree.Add("file.txt")
		require.NoError(t, err)
		hash, commitErr := worktree.Commit(message, &git.CommitOptions{
			Author: &object.Signature{
				Name:  "Updatecli Test",
				Email: "test@updatecli.io",
				When:  when,
			},
		})
		require.NoError(t, commitErr)
		return hash
	}

	boundaryHash := commit("boundary", "boundary commit", commitDaysAgo(10))
	tip := commit("tip", "tip commit", commitDaysAgo(1))

	// Point the oldest commit at a parent absent from the object store, exactly as the
	// oldest commit of a shallow clone does.
	boundary, err := repository.CommitObject(boundaryHash)
	require.NoError(t, err)
	boundary.ParentHashes = []plumbing.Hash{plumbing.NewHash("0123456789abcdef0123456789abcdef01234567")}

	truncatedBoundary := storeCommit(t, repository, boundary)

	// Re-parent the tip onto the rewritten boundary commit.
	tipCommit, err := repository.CommitObject(tip)
	require.NoError(t, err)
	tipCommit.ParentHashes = []plumbing.Hash{truncatedBoundary}
	truncatedTip := storeCommit(t, repository, tipCommit)
	require.NoError(t, repository.Storer.SetReference(
		plumbing.NewHashReference(plumbing.NewBranchReferenceName("master"), truncatedTip)))

	handler := GoGit{}

	/*
		The commit on the shallow boundary must be matched before its missing parents are
		looked up. The go-git iterators load the parents of a commit before handing it
		over, so they drop this commit entirely -- which is the one a `depth` limited
		clone is the most likely to want.
	*/
	t.Run("the commit on the boundary is still matched", func(t *testing.T) {
		got, err := handler.SearchCommit(directory, "", olderThan(5))
		require.NoError(t, err)
		assert.Equal(t, truncatedBoundary.String(), got.Hash)
	})

	t.Run("a newer commit is preferred over the boundary", func(t *testing.T) {
		got, err := handler.SearchCommit(directory, "", func(time.Time) bool { return true })
		require.NoError(t, err)
		assert.Equal(t, truncatedTip.String(), got.Hash)
	})

	t.Run("walking past the boundary reports a truncated history rather than failing", func(t *testing.T) {
		_, err := handler.SearchCommit(directory, "", olderThan(365))
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrNoCommitFound)
		assert.ErrorIs(t, err, ErrTruncatedHistory)
	})
}

func TestIsAncestor(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	worktree, err := repository.Worktree()
	require.NoError(t, err)

	commit := func(content string) string {
		require.NoError(t, os.WriteFile(directory+"/file.txt", []byte(content), 0o600))
		_, err = worktree.Add("file.txt")
		require.NoError(t, err)
		hash, commitErr := worktree.Commit(content, &git.CommitOptions{
			Author: &object.Signature{
				Name:  "Updatecli Test",
				Email: "test@updatecli.io",
				When:  time.Now(),
			},
		})
		require.NoError(t, commitErr)
		return hash.String()
	}

	first := commit("first")
	second := commit("second")
	unknown := "0123456789012345678901234567890123456789"

	handler := GoGit{}
	tests := []struct {
		name       string
		ancestor   string
		descendant string
		want       bool
	}{
		{name: "older commit", ancestor: first, descendant: second, want: true},
		{name: "same commit", ancestor: second, descendant: second, want: true},
		{name: "newer commit", ancestor: second, descendant: first, want: false},
		{name: "unknown ancestor", ancestor: unknown, descendant: second, want: false},
		{name: "unknown descendant", ancestor: first, descendant: unknown, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := handler.IsAncestor(tt.ancestor, tt.descendant, directory)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	_, err = handler.IsAncestor(first, second, directory+"/missing")
	require.Error(t, err)
}

func TestCommitsBetween(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	commit := func(message string, when time.Time, parents ...plumbing.Hash) plumbing.Hash {
		signature := object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: when}
		return storeCommit(t, repository, &object.Commit{Author: signature, Committer: signature, Message: message, ParentHashes: parents})
	}

	/*
	  master  first --- from --- mainline ------ merge
	                       \                    /
	  feature               `--- feature -----'
	*/
	first := commit("first commit", commitDaysAgo(30))
	from := commit("from commit\n\nwith a body", commitDaysAgo(20), first)
	feature := commit("feature commit\n\nwith a body", commitDaysAgo(5), from)
	mainline := commit("mainline commit", commitDaysAgo(10), from)
	merge := commit("merge commit", commitDaysAgo(0), mainline, feature)

	handler := GoGit{}
	tests := []struct {
		name     string
		from, to string
		want     []CommitSummary
		wantErr  string
	}{
		{
			name: "range with a merge, newest first",
			from: from.String(),
			to:   merge.String(),
			want: []CommitSummary{
				{Hash: merge.String(), Subject: "merge commit"},
				{Hash: feature.String(), Subject: "feature commit"},
				{Hash: mainline.String(), Subject: "mainline commit"},
			},
		},
		{
			name: "short hashes",
			from: first.String()[:7],
			to:   from.String()[:7],
			want: []CommitSummary{{Hash: from.String(), Subject: "from commit"}},
		},
		{name: "same commit", from: merge.String(), to: merge.String(), want: []CommitSummary{}},
		{name: "unknown from", from: "0123456789abcdef0123456789abcdef01234567", to: merge.String(), wantErr: "resolving"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := handler.CommitsBetween(directory, tt.from, tt.to)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCommitsBetweenTruncatedHistory(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	signature := object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: commitDaysAgo(2)}

	// The oldest commit points at a parent absent from the object store, as the
	// oldest commit of a shallow clone does.
	boundary := storeCommit(t, repository, &object.Commit{
		Author: signature, Committer: signature, Message: "boundary commit",
		ParentHashes: []plumbing.Hash{plumbing.NewHash("0123456789abcdef0123456789abcdef01234567")},
	})
	signature.When = commitDaysAgo(1)
	tip := storeCommit(t, repository, &object.Commit{
		Author: signature, Committer: signature, Message: "tip commit",
		ParentHashes: []plumbing.Hash{boundary},
	})

	got, err := GoGit{}.CommitsBetween(directory, boundary.String(), tip.String())
	require.NoError(t, err)
	assert.Equal(t, []CommitSummary{{Hash: tip.String(), Subject: "tip commit"}}, got)
}

func TestCommitsBetweenTruncatedFrom(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	signature := object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: commitDaysAgo(2)}
	store := func(message string, parents ...plumbing.Hash) plumbing.Hash {
		return storeCommit(t, repository, &object.Commit{Author: signature, Committer: signature, Message: message, ParentHashes: parents})
	}

	// "from" may already contain "old" through its missing parent.
	old := store("old commit")
	from := store("from commit", plumbing.NewHash("0123456789abcdef0123456789abcdef01234567"))
	to := store("to commit", from, old)

	_, err = GoGit{}.CommitsBetween(directory, from.String(), to.String())
	assert.ErrorIs(t, err, ErrTruncatedHistory)
}

func TestCommitsBetweenTags(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	signature := object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: commitDaysAgo(2)}
	from := storeCommit(t, repository, &object.Commit{Author: signature, Committer: signature, Message: "from commit"})
	to := storeCommit(t, repository, &object.Commit{
		Author: signature, Committer: signature, Message: "to commit", ParentHashes: []plumbing.Hash{from},
	})
	annotated := &git.CreateTagOptions{Message: "annotated", Tagger: &signature}

	for _, name := range []string{"v%s", "pkg@%s", "@scope/pkg@%s"} {
		t.Run(name, func(t *testing.T) {
			tag := func(version string, hash plumbing.Hash, options *git.CreateTagOptions) *plumbing.Reference {
				reference, err := repository.CreateTag(fmt.Sprintf(name, version), hash, options)
				require.NoError(t, err)
				return reference
			}
			lightweight := tag("1.0.0", from, nil)
			direct := tag("1.1.0", to, annotated)
			nested := tag("1.1.0-nested", direct.Hash(), annotated)

			for _, target := range []*plumbing.Reference{direct, nested} {
				got, err := GoGit{}.CommitsBetween(directory, lightweight.Name().String(), target.Name().String())
				require.NoError(t, err)
				assert.Equal(t, []CommitSummary{{Hash: to.String(), Subject: "to commit"}}, got)
			}
		})
	}

	t.Run("unknown tag", func(t *testing.T) {
		_, err := GoGit{}.CommitsBetween(directory, "refs/tags/v0.0.0", to.String())
		assert.ErrorContains(t, err, "resolving")
	})
}

func TestCommitsBetweenTruncatedTo(t *testing.T) {
	directory := t.TempDir()
	repository, err := git.PlainInit(directory, false)
	require.NoError(t, err)

	signature := object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: commitDaysAgo(2)}
	store := func(message string, parents ...plumbing.Hash) string {
		return storeCommit(t, repository, &object.Commit{Author: signature, Committer: signature, Message: message, ParentHashes: parents}).String()
	}
	missing := plumbing.NewHash("0123456789abcdef0123456789abcdef01234567")

	root := store("root commit")
	boundary := store("boundary commit", missing)
	tip := store("tip commit", plumbing.NewHash(boundary))
	merge := store("merge commit", plumbing.NewHash(root), missing)
	sibling := store("sibling commit", missing)

	t.Run("from is a root commit", func(t *testing.T) {
		_, err := GoGit{}.CommitsBetween(directory, root, tip)
		assert.ErrorIs(t, err, ErrTruncatedHistory)
	})
	t.Run("other parent of a merge", func(t *testing.T) {
		_, err := GoGit{}.CommitsBetween(directory, root, merge)
		assert.ErrorIs(t, err, ErrTruncatedHistory)
	})
	t.Run("from contains the missing commit", func(t *testing.T) {
		child := store("child commit", plumbing.NewHash(sibling), missing)
		got, err := GoGit{}.CommitsBetween(directory, sibling, child)
		require.NoError(t, err)
		assert.Equal(t, []CommitSummary{{Hash: child, Subject: "child commit"}}, got)
	})
}

func TestCommitsBetweenListsChildrenFirst(t *testing.T) {
	tests := []struct {
		name string
		// step is the time between a commit and the next one.
		step time.Duration
	}{
		{name: "same date"},
		{name: "clock going backwards", step: -time.Hour},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			directory := t.TempDir()
			repository, err := git.PlainInit(directory, false)
			require.NoError(t, err)

			when := commitDaysAgo(2)
			store := func(message string, parents ...plumbing.Hash) plumbing.Hash {
				when = when.Add(tt.step)
				signature := object.Signature{Name: "Updatecli Test", Email: "test@updatecli.io", When: when}
				return storeCommit(t, repository, &object.Commit{Author: signature, Committer: signature, Message: message, ParentHashes: parents})
			}

			from := store("from")
			tip := from
			var want []string
			for i := range 10 {
				message := fmt.Sprintf("commit %d", i)
				tip = store(message, tip)
				want = append([]string{message}, want...)
			}
			side := store("side", from)
			merge := store("merge", tip, side)

			commits, err := GoGit{}.CommitsBetween(directory, from.String(), tip.String())
			require.NoError(t, err)
			var got []string
			for _, commit := range commits {
				got = append(got, commit.Subject)
			}
			assert.Equal(t, want, got)

			commits, err = GoGit{}.CommitsBetween(directory, from.String(), merge.String())
			require.NoError(t, err)
			require.Len(t, commits, 12)
			assert.Equal(t, "merge", commits[0].Subject)
		})
	}
}

// storeCommit writes c to the object store as is, without a worktree.
func storeCommit(t *testing.T, repository *git.Repository, c *object.Commit) plumbing.Hash {
	t.Helper()
	encoded := repository.Storer.NewEncodedObject()
	require.NoError(t, c.Encode(encoded))
	hash, err := repository.Storer.SetEncodedObject(encoded)
	require.NoError(t, err)
	return hash
}
