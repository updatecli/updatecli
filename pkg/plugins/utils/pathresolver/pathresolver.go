package pathresolver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
)

const (
	// ManifestPrefix marks a path that belongs to the manifest, or to the policy shipping
	// it, rather than to the repository being updated, such as a template shipped next to
	// the manifest:
	//
	//	template: manifest://../assets/workflow.yaml
	//
	// The rest of the path is relative to the directory holding the manifest file, whatever
	// "relativepaths" says and even when the resource has an "scmid". It must stay within
	// ManifestAssets.Root, and outside any ".git" directory. Such a path is read only:
	// only Resolve, ResolveAll and ResolveReadOnly understand it, and a target can only use
	// it for a file it reads, through ResolveReadOnly.
	ManifestPrefix = "manifest://"
)

// Resolver tells a resource where its relative paths resolve from and, when Updatecli
// works from an SCM checkout, the boundary those paths must stay within.
//
// Keeping the two apart lets a manifest resolve paths against its own directory while
// paths inside an SCM checkout stay contained.
type Resolver struct {
	// BaseDir is the directory relative paths resolve against.
	// An empty value means the process working directory.
	BaseDir string
	// Boundary is the directory a resolved path must stay within.
	// An empty value means there is no boundary, which is the case for a local run
	// without an SCM checkout.
	Boundary string
	// ManifestDir is where relative paths resolve from when the SCM checkout does not
	// apply to them: the directory of the manifest with "relativepaths: manifest", or the
	// process working directory when empty. It is set with or without an SCM. Unlike
	// Assets.Dir, it is empty by default.
	ManifestDir string
	// Assets locates the paths written with the "manifest://" prefix.
	Assets ManifestAssets
	// forTarget is set for the resolver of a target, which writes the files Resolve
	// returns: Resolve then refuses "manifest://" paths.
	forTarget bool
}

// ManifestAssets tells where the "manifest://" paths of a manifest resolve: the files
// shipped with the manifest, or with the policy holding it. Its zero value, for a manifest
// Updatecli generated in memory, accepts no "manifest://" path.
type ManifestAssets struct {
	// Dir is the directory holding the manifest file.
	Dir string
	// Root is the directory "manifest://" paths must stay within: the root of a policy
	// pulled from a registry, else the git repository holding the manifest, else Dir.
	Root string
}

// IsManifestPath reports whether a path uses the "manifest://" prefix.
func IsManifestPath(path string) bool {
	return strings.HasPrefix(path, ManifestPrefix)
}

// ScmDirectoryGetter is the part of an scm handler a path resolver needs: the directory
// where the repository was checked out. It is declared here instead of imported from the
// pipeline so that this package has no internal dependencies and every resource can use it.
type ScmDirectoryGetter interface {
	GetDirectory() (directory string)
}

// New builds the path resolver handed to a resource.
//
// With an scm, the checkout directory is both where relative paths resolve from and the
// boundary they must stay within. Without one there is no boundary to enforce, and paths
// resolve from baseDir: the directory of the manifest that declared them, or the process
// working directory when baseDir is empty.
//
// assets tells where the "manifest://" paths of the manifest resolve, with or without
// an scm.
func New(scmHandler ScmDirectoryGetter, baseDir string, assets ManifestAssets) Resolver {
	if scmHandler == nil {
		return Resolver{BaseDir: baseDir, ManifestDir: baseDir, Assets: assets}
	}

	scmDirectory := scmHandler.GetDirectory()

	return Resolver{BaseDir: scmDirectory, Boundary: scmDirectory, ManifestDir: baseDir, Assets: assets}
}

// ForTarget returns a copy of the resolver for a target. A target writes the files Resolve
// returns, and a "manifest://" path names a file of the manifest or of a pulled policy,
// never one of the repository being updated, so Resolve refuses it. A file the target only
// reads, such as a template, goes through ResolveReadOnly instead.
func (r Resolver) ForTarget() Resolver {
	r.forTarget = true
	return r
}

// Resolve turns a user provided path into the path Updatecli must read from or write to.
//
// http:// and https:// locations are returned unchanged, since they are fetched over the
// network.
//
// An absolute path is returned unchanged when there is no boundary, and rejected otherwise.
// Within an SCM checkout, a path that resolves outside of it almost always means an upstream
// value (such as a {{ source }} output) was injected into a source, condition or target path.
// The pipeline must then fail instead of reading from or writing to a location an attacker
// chose, so the path is rejected, not clamped. See GHSA-hj4x-hm4v-7wpw.
//
// A "manifest://" path resolves from the manifest directory and must stay within the
// manifest root, with or without an SCM checkout. A target's resolver refuses it, since
// the target would write to it (see ForTarget).
func (r Resolver) Resolve(path string) (string, error) {
	if rest, ok := strings.CutPrefix(path, ManifestPrefix); ok {
		if r.forTarget {
			return "", fmt.Errorf(
				"path %q is not allowed: a target cannot write to a %q path, which is read only",
				path, ManifestPrefix)
		}

		return r.resolveManifestPath(path, rest)
	}

	resolvedPath := r.Join(path)

	if r.Boundary == "" || isRemoteLocation(path) {
		return resolvedPath, nil
	}

	if filepath.IsAbs(path) {
		return "", fmt.Errorf(
			"absolute path %q is not allowed: files must stay within the working directory %q",
			path, r.Boundary)
	}

	relPath, err := filepath.Rel(r.Boundary, resolvedPath)
	if err != nil {
		return "", fmt.Errorf(
			"unable to verify that path %q stays within the working directory %q: %w",
			path, r.Boundary, err)
	}

	if relPath == ".." || strings.HasPrefix(relPath, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf(
			"path %q escapes the working directory %q",
			path, r.Boundary)
	}

	return resolvedPath, nil
}

// ResolveReadOnly is Resolve for a file a resource only reads, such as the template of a
// file target. It accepts a "manifest://" path even from a target's resolver.
func (r Resolver) ResolveReadOnly(path string) (string, error) {
	r.forTarget = false
	return r.Resolve(path)
}

// ResolveAll resolves every path of a list, such as the "files" attribute shared by the
// file based resources. It returns on the first path it cannot resolve.
func (r Resolver) ResolveAll(paths []string) ([]string, error) {
	resolvedPaths := make([]string, len(paths))

	for i := range paths {
		resolvedPath, err := r.Resolve(paths[i])
		if err != nil {
			return nil, err
		}

		resolvedPaths[i] = resolvedPath
	}

	return resolvedPaths, nil
}

// resolveManifestPath resolves the rest of a "manifest://" path and checks it stays within
// the manifest root and outside any ".git" directory. path is the full path, used in error
// messages.
func (r Resolver) resolveManifestPath(path, rest string) (string, error) {
	if r.Assets.Dir == "" || r.Assets.Root == "" {
		return "", fmt.Errorf(
			"path %q cannot be resolved: the manifest was not read from a file", path)
	}

	rest = filepath.FromSlash(rest)

	if rest == "" || filepath.IsAbs(rest) || filepath.VolumeName(rest) != "" {
		return "", fmt.Errorf(
			"path %q is not allowed: a %q path must be relative to the manifest directory",
			path, ManifestPrefix)
	}

	resolvedPath := filepath.Join(r.Assets.Dir, rest)

	if err := checkManifestRoot(path, resolvedPath, r.Assets.Root); err != nil {
		return "", err
	}

	// A symlink within the root can point outside it, or into ".git", so the check is
	// repeated on the real path. A path that does not exist cannot be read: it is returned
	// as is, and reading it fails.
	realPath, err := filepath.EvalSymlinks(resolvedPath)
	if errors.Is(err, fs.ErrNotExist) {
		return resolvedPath, nil
	}
	if err != nil {
		return "", fmt.Errorf("unable to resolve the symlinks of path %q: %w", path, err)
	}

	realRoot, err := filepath.EvalSymlinks(r.Assets.Root)
	if err != nil {
		return "", fmt.Errorf("unable to resolve the symlinks of the manifest root %q: %w", r.Assets.Root, err)
	}

	if err := checkManifestRoot(path, realPath, realRoot); err != nil {
		return "", err
	}

	return resolvedPath, nil
}

// checkManifestRoot checks that resolvedPath, the location of the "manifest://" path
// path, stays within root and outside any ".git" directory.
func checkManifestRoot(path, resolvedPath, root string) error {
	relPath, err := filepath.Rel(root, resolvedPath)
	if err != nil {
		return fmt.Errorf(
			"unable to verify that path %q stays within the manifest root %q: %w",
			path, root, err)
	}

	if relPath == ".." || strings.HasPrefix(relPath, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("path %q escapes the manifest root %q", path, root)
	}

	// The git metadata of the repository holding the manifest can hold credentials, such
	// as a token in a remote URL. It is never a file a manifest ships.
	for _, element := range strings.Split(relPath, string(os.PathSeparator)) {
		if strings.EqualFold(element, ".git") {
			return fmt.Errorf("path %q is not allowed: it reads git metadata", path)
		}
	}

	return nil
}

// Join resolves a path against the base directory without enforcing the boundary.
//
// It is meant for locations Updatecli only uses to find something, such as a git
// repository, a chart directory or the working directory of a shell command. Those can
// legitimately sit outside of an SCM checkout. Files Updatecli reads from or writes to go
// through Resolve instead.
//
// It follows filepath.Join semantics, so an empty path resolves to the base directory
// itself. A caller for which an empty value means "unset" must test for it before calling
// Join.
//
// It does not understand "manifest://" paths, which carry no special meaning here: a
// resource that wants them must use Resolve, which checks them.
func (r Resolver) Join(path string) string {
	if r.BaseDir == "" || isRemoteLocation(path) || filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(r.BaseDir, path)
}

// JoinRooted is like Join, except that within an SCM checkout an absolute path is rooted at
// the checkout: "/Dockerfile" becomes "<checkout>/Dockerfile".
//
// It is for the resources that always joined their path under the checkout: an absolute
// path then can neither read a host file nor change which file an existing manifest reads.
func (r Resolver) JoinRooted(path string) string {
	if r.Boundary == "" || isRemoteLocation(path) || !filepath.IsAbs(path) {
		return r.Join(path)
	}

	return filepath.Join(r.BaseDir, path)
}

// JoinManifest resolves a path against the manifest directory, ignoring any SCM checkout.
//
// It is meant for settings documented as overriding the scm, such as the "path" of the git
// resources. They resolve from the manifest directory, or from the process working
// directory by default.
func (r Resolver) JoinManifest(path string) string {
	return Resolver{BaseDir: r.ManifestDir}.Join(path)
}

// Dir returns the directory relative paths resolve against, falling back to the process
// working directory when the resolver does not define one.
func (r Resolver) Dir() string {
	if r.BaseDir != "" {
		return r.BaseDir
	}

	workingDirectory, err := os.Getwd()
	if err != nil {
		log.Debugln("fail getting current working directory")
		return "."
	}

	return workingDirectory
}

// RepositoryDir returns the git repository a git resource reads from when it names neither
// a url nor a path: the SCM checkout, or else the process working directory.
//
// Unlike Dir, it never falls back to the manifest directory. Git opens a repository from its
// root only, and a manifest usually sits deeper in the repository, such as in updatecli.d.
func (r Resolver) RepositoryDir() string {
	return Resolver{BaseDir: r.Boundary}.Dir()
}

// isRemoteLocation reports whether a path is fetched over the network rather than read
// from the filesystem.
func isRemoteLocation(path string) bool {
	return strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "http://")
}
