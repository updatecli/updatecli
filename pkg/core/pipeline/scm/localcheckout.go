package scm

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/updatecli/updatecli/pkg/plugins/scms/stash"
	"github.com/updatecli/updatecli/pkg/plugins/utils/gitgeneric"
)

var (
	// ErrLocalCheckoutReadOnly is returned by every scm operation that would change the local
	// checkout or a remote. A local checkout is only read, by updatecli diff.
	ErrLocalCheckoutReadOnly = errors.New("the local checkout is read only")

	// ErrLocalCheckoutRemoteUnknown is returned when asked about the remote state of a
	// working branch: the local checkout never fetches it.
	ErrLocalCheckoutRemoteUnknown = errors.New("the local checkout can't tell the state of the remote working branch")

	_ ScmHandler = (*localCheckoutHandler)(nil)
)

// LocalCheckout is the git repository Updatecli runs from, read in place of a fresh clone by
// every scm describing it.
type LocalCheckout struct {
	// Directory is the root of the repository.
	Directory string
	// remotes maps the repository key of each remote, see repositoryKey, to the remote name.
	remotes map[string]string
	// stashRemotes maps the same keys, reduced by stashKey, to the remote name. Only stash
	// scms are compared with them.
	stashRemotes map[string]string
}

// NewLocalCheckout reads the remotes of the git repository whose root is directory. It fails
// when the repository has no remote, as no scm could then match it.
func NewLocalCheckout(directory string, gitHandler gitgeneric.GitHandler) (*LocalCheckout, error) {
	remotes, err := gitHandler.RemoteURLs(directory)
	if err != nil {
		return nil, fmt.Errorf("reading the git remotes of %q: %w", directory, err)
	}

	// When several remotes describe the same repository, origin wins, then the first name in
	// alphabetical order, so the name logged is stable.
	names := slices.Sorted(maps.Keys(remotes))
	if i := slices.Index(names, "origin"); i > 0 {
		names = append([]string{"origin"}, slices.Delete(names, i, i+1)...)
	}

	keys := map[string]string{}
	stashKeys := map[string]string{}
	for _, name := range names {
		key := repositoryKey(remotes[name])
		if key == "" {
			continue
		}
		if _, found := keys[key]; !found {
			keys[key] = name
		}
		if _, found := stashKeys[stashKey(key)]; !found {
			stashKeys[stashKey(key)] = name
		}
	}

	if len(keys) == 0 {
		return nil, fmt.Errorf("the git repository %q has no remote, so no scm can describe it", directory)
	}

	return &LocalCheckout{Directory: directory, remotes: keys, stashRemotes: stashKeys}, nil
}

// Match reports whether handler describes the repository of the local checkout, and through
// which remote. Every remote counts, not only origin: in a fork, origin is usually the fork
// while a manifest describes the upstream repository.
//
// Only the repository is compared, never the branch: authors usually work on a short lived
// branch while a manifest targets a branch such as main.
func (l *LocalCheckout) Match(handler ScmHandler) (remote string, ok bool) {
	key := repositoryKey(handler.GetURL())
	if key == "" {
		return "", false
	}

	if _, isStash := Unwrap(handler).(*stash.Stash); isStash {
		remote, ok = l.stashRemotes[stashKey(key)]
		return remote, ok
	}

	remote, ok = l.remotes[key]

	return remote, ok
}

// Wrap returns a read only handler reading the local checkout in place of the clone of
// handler. Only methods describing the repository, such as its URL and branches, are forwarded
// to handler, whose own clone never exists.
func (l *LocalCheckout) Wrap(handler ScmHandler) ScmHandler {
	return &localCheckoutHandler{inner: handler, directory: l.Directory}
}

// IsLocalCheckout reports whether handler reads the local checkout.
func IsLocalCheckout(handler ScmHandler) bool {
	_, ok := handler.(*localCheckoutHandler)
	return ok
}

// Unwrap returns the scm handler a local checkout handler reads in place of, or handler
// itself. Actions use it to reach their scm kind, such as github, which only describes the
// repository to them: no action changes anything in updatecli diff, the only command reading
// a local checkout.
func Unwrap(handler ScmHandler) ScmHandler {
	if l, ok := handler.(*localCheckoutHandler); ok {
		return l.inner
	}

	return handler
}

// localCheckoutHandler reads the local checkout in place of a clone. It never changes the git
// state of the checkout nor any remote: there is no clone, checkout, commit, push or cleanup.
type localCheckoutHandler struct {
	inner     ScmHandler
	directory string
}

// GetDirectory returns the root of the local checkout, so relative paths resolve against it
// exactly as they would against a clone.
func (l *localCheckoutHandler) GetDirectory() string {
	return l.directory
}

// Clone does nothing: the local checkout already exists.
func (l *localCheckoutHandler) Clone() (string, error) {
	return l.directory, nil
}

// Checkout keeps the branch and the uncommitted changes of the local checkout.
func (l *localCheckoutHandler) Checkout() error {
	return nil
}

// Clean does nothing: the local checkout is never removed.
func (l *localCheckoutHandler) Clean() error {
	return nil
}

// CleanWorkingBranch does nothing: no working branch is ever created.
func (l *localCheckoutHandler) CleanWorkingBranch() (bool, error) {
	return false, nil
}

// GetChangedFiles returns no file. Every file git sees as changed in the local checkout was
// changed by its author: updatecli diff writes no file, and skips the shell targets of a local
// checkout, as their command could.
func (l *localCheckoutHandler) GetChangedFiles(_ string) ([]string, error) {
	return nil, nil
}

// IsRemoteWorkingBranchExist fails, as the answer is unknown: reporting the branch as absent
// would let a later autodiscovery track run where updatecli apply would make it wait. The
// engine treats a failed lookup as a pending update.
func (l *localCheckoutHandler) IsRemoteWorkingBranchExist() (bool, error) {
	return false, ErrLocalCheckoutRemoteUnknown
}

// IsRemoteBranchExist fails as the local checkout never contacts the remote.
func (l *localCheckoutHandler) IsRemoteBranchExist(_ string) (bool, error) {
	return false, ErrLocalCheckoutRemoteUnknown
}

// IsRemoteBranchUpToDate fails: it is only needed before pushing.
func (l *localCheckoutHandler) IsRemoteBranchUpToDate() (bool, error) {
	return false, ErrLocalCheckoutReadOnly
}

// Add fails: the local checkout is read only.
func (l *localCheckoutHandler) Add(_ []string) error {
	return ErrLocalCheckoutReadOnly
}

// Commit fails: the local checkout is read only.
func (l *localCheckoutHandler) Commit(_ context.Context, _ string) error {
	return ErrLocalCheckoutReadOnly
}

// Push fails: the local checkout is read only.
func (l *localCheckoutHandler) Push() (bool, error) {
	return false, ErrLocalCheckoutReadOnly
}

// PushTag fails: the local checkout is read only.
func (l *localCheckoutHandler) PushTag(_ string) error {
	return ErrLocalCheckoutReadOnly
}

// PushBranch fails: the local checkout is read only.
func (l *localCheckoutHandler) PushBranch(_ string) error {
	return ErrLocalCheckoutReadOnly
}

// GetBranches returns the branches of the scm, as described in the manifest.
func (l *localCheckoutHandler) GetBranches() (sourceBranch, workingBranch, targetBranch string) {
	return l.inner.GetBranches()
}

// GetURL returns the repository URL of the scm.
func (l *localCheckoutHandler) GetURL() string {
	return l.inner.GetURL()
}

// Summary describes the scm and the local checkout read in its place.
func (l *localCheckoutHandler) Summary() string {
	return fmt.Sprintf("%s (local checkout %s)", l.inner.Summary(), l.directory)
}

// repositoryKey reduces a repository URL to "host/path", so the https and ssh forms of the
// same repository compare equal. It returns an empty string for an empty URL.
func repositoryKey(rawURL string) string {
	key := strings.TrimSpace(rawURL)

	hasScheme := false
	if i := strings.Index(key, "://"); i >= 0 {
		key = key[i+len("://"):]
		hasScheme = true
	}

	host, path, _ := strings.Cut(key, "/")

	// Credentials or an ssh user: "user:password@host" or "git@host:owner/repo".
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}

	if h, rest, found := strings.Cut(host, ":"); found {
		host = h
		if !hasScheme {
			// scp-like ssh form "host:owner/repo". With a scheme, what follows the colon is a
			// port, which differs between https and ssh, so it is dropped.
			path = strings.TrimSuffix(strings.TrimPrefix(rest+"/"+path, "/"), "/")
		}
	}

	path = strings.Trim(strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git"), "/")

	// Azure DevOps spells the same repository "dev.azure.com/org/project/_git/repo" over https
	// and "ssh.dev.azure.com:v3/org/project/repo" over ssh.
	switch strings.ToLower(host) {
	case "ssh.dev.azure.com":
		host = "dev.azure.com"
		path = strings.TrimPrefix(path, "v3/")
	case "dev.azure.com":
		path = strings.Replace(path, "/_git/", "/", 1)
	}

	if host == "" && path == "" {
		return ""
	}

	return strings.ToLower(host + "/" + path)
}

// stashKey reduces the repository key of a Bitbucket Server repository to "host/project/repo".
// Bitbucket Server spells the same repository "host/<context path>/scm/project/repo" over
// https and "host:7999/project/repo" over ssh. It only applies to stash scms: on another host,
// such as GitLab, a group named "scm" is part of the repository path.
func stashKey(key string) string {
	segments := strings.Split(key, "/")
	if len(segments) >= 4 && segments[len(segments)-3] == "scm" {
		return strings.Join([]string{segments[0], segments[len(segments)-2], segments[len(segments)-1]}, "/")
	}

	return key
}
