// Package purl builds the package URL (purl) identifying the package a resource
// queries. Updatecli reports carry it on source results, so tools reading reports,
// such as Udash, can tell which sources follow the same dependency whatever their
// kind or parameters.
//
// A purl built here never carries a version: the version is the source value.
// The string is always canonical, because consumers compare purls as plain strings
// and two spellings of the same package would split one dependency in two.
package purl

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	packageurl "github.com/package-url/packageurl-go"
)

const (
	// QualifierRepositoryURL identifies the registry or repository serving a package,
	// when it is not the default one of its type.
	QualifierRepositoryURL = "repository_url"
	// QualifierVCSURL identifies the git repository of a generic package.
	QualifierVCSURL = "vcs_url"
	// QualifierDownloadURL is the url a package is downloaded from. Updatecli never
	// sets it, but a purl written in a manifest may.
	QualifierDownloadURL = "download_url"

	// schemeHTTP and schemeHTTPS are the web url schemes, whose default ports a
	// canonical url leaves out.
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

var (
	// ErrVersion is returned when a purl meant to identify a package carries a version.
	ErrVersion = errors.New("a purl identifying a package must not carry a version")
	// errInURLCredentials is returned when a url carries credentials Updatecli cannot
	// strip. The url is not quoted.
	errInURLCredentials = errors.New("the url carries credentials that cannot be removed")
	// errQualifierCredentials is returned when a purl may carry a secret or a local
	// path that Updatecli cannot remove. Nothing of the purl is quoted.
	errQualifierCredentials = errors.New("the purl may carry a secret or a local path")
	// ErrInvalidRepositoryURL is returned when a registry url cannot be parsed. The url
	// is not quoted, as it may carry credentials.
	ErrInvalidRepositoryURL = errors.New("the registry url is not a valid url")

	// urlQualifiers lists the qualifiers holding a url, which must not carry secrets.
	urlQualifiers = map[string]bool{
		QualifierRepositoryURL: true,
		QualifierVCSURL:        true,
		QualifierDownloadURL:   true,
	}

	// allowedSchemes lists the url schemes a purl url qualifier may use. Any other,
	// such as "file", "unix" or a git remote helper, names no remote package.
	allowedSchemes = map[string]bool{
		schemeHTTP:  true,
		schemeHTTPS: true,
		"ssh":       true,
		"git":       true,
		"git+http":  true,
		"git+https": true,
		"git+ssh":   true,
		"oci":       true,
	}

	// schemeWithoutSlashes matches a value starting with a scheme not followed by "//",
	// such as "file:/home/alice", "unix:/run" or "ext::command", which no registry
	// uses. A host followed by a port, such as "registry:5000", does not match.
	schemeWithoutSlashes = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:([^0-9]|$)`)

	// manifestQualifierKeys lists the qualifiers a purl written in a manifest may hold:
	// the ones of the purl specification. Any other key, such as one split from the
	// unencoded query of a url, is refused.
	manifestQualifierKeys = map[string]bool{
		QualifierRepositoryURL: true,
		QualifierVCSURL:        true,
		QualifierDownloadURL:   true,
		"arch":                 true,
		"build":                true,
		"channel":              true,
		"checksum":             true,
		"classifier":           true,
		"distro":               true,
		"epoch":                true,
		"extension":            true,
		"file_name":            true,
		"os":                   true,
		"platform":             true,
		"prev":                 true,
		"rrev":                 true,
		"subdir":               true,
		"tag":                  true,
		"tag_id":               true,
		"type":                 true,
		"user":                 true,
	}

	// localHostNames lists names of the machine running Updatecli, or of the host of
	// its container, besides "localhost", "*.localhost" and "*.internal".
	localHostNames = map[string]bool{
		"localhost.localdomain":   true,
		"ip6-localhost":           true,
		"ip6-loopback":            true,
		"localhost4":              true,
		"localhost4.localdomain4": true,
		"localhost6":              true,
		"localhost6.localdomain6": true,
	}

	// plainValue matches the value of a qualifier that is neither a url nor a checksum,
	// such as "amd64", "jar" or "linux/amd64": no ":", so no "user:secret" pair or
	// drive letter.
	plainValue = regexp.MustCompile(`^[A-Za-z0-9._~+,/-]+$`)

	// checksumValue matches the "checksum" qualifier: comma separated algorithm:hex
	// pairs, such as "sha256:3f2a...".
	checksumValue = regexp.MustCompile(`^[a-z0-9-]+:[0-9a-f]+(,[a-z0-9-]+:[0-9a-f]+)*$`)

	// purlTypePattern matches a purl type, as the specification defines it.
	purlTypePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9.+-]*$`)

	// plainSubpath matches the subpath of a purl, a relative path.
	plainSubpath = regexp.MustCompile(`^[A-Za-z0-9._~/-]*$`)

	// defaultRepositories lists, by purl type, the urls of the default registry of the
	// type. A package served by one of them gets no "repository_url" qualifier, so it
	// keeps one identity whatever spelling the manifest uses. Docker registries are
	// hosts, as the docker "repository_url" qualifier holds a host.
	defaultRepositories = map[string][]string{
		packageurl.TypeCargo: {
			"https://crates.io/api/v1/crates",
			"https://crates.io",
			"https://index.crates.io",
			"https://github.com/rust-lang/crates.io-index",
			"https://github.com/rust-lang/crates.io-index.git",
		},
		packageurl.TypeDocker: {
			"index.docker.io",
			"docker.io",
			"registry-1.docker.io",
		},
		packageurl.TypeMaven: {
			"https://repo1.maven.org/maven2",
			"https://repo.maven.apache.org/maven2",
		},
		packageurl.TypeNPM: {
			"https://registry.npmjs.org",
		},
		packageurl.TypePyPi: {
			"https://pypi.org",
		},
		"bazel": {
			"https://raw.githubusercontent.com/bazelbuild/bazel-central-registry/main",
			"https://bcr.bazel.build",
		},
		// The terraform "repository_url" qualifier holds a registry hostname.
		"terraform": {
			"registry.terraform.io",
		},
	}

	// pypiSeparators matches the runs of separators PEP 503 folds into a single "-".
	pypiSeparators = regexp.MustCompile(`[-_.]+`)

	// repoHostTypes maps the git hosting services having a purl type to that type.
	// Self-hosted instances use the generic type, as their host alone does not
	// identify a service.
	repoHostTypes = map[string]string{
		"github.com":    packageurl.TypeGithub,
		"gitlab.com":    packageurl.TypeGitlab,
		"bitbucket.org": packageurl.TypeBitbucket,
	}
)

// Build returns the canonical purl of a package, without version.
// Qualifiers with an empty value are left out.
func Build(purlType, namespace, name string, qualifiers map[string]string) (string, error) {
	// Plugins build the namespace and name from configuration, which may hold a url.
	if unsafePart(namespace, true) || unsafePart(name, false) {
		return "", errQualifierCredentials
	}

	q := map[string]string{}
	for key, value := range qualifiers {
		if value == "" {
			continue
		}
		// Last guard before a purl is published: a url qualifier must have the shape
		// of a remote url without credentials, query or fragment. Keys are matched
		// lower-cased, as normalisation lower-cases them afterwards.
		if urlQualifiers[strings.ToLower(key)] {
			if u, ok := checkURL(value); !ok || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
				return "", errQualifierCredentials
			}
		}
		q[key] = value
	}

	p := packageurl.NewPackageURL(purlType, namespace, name, "", qualifiersFromMap(q), "")
	if err := normalize(p); err != nil {
		return "", fmt.Errorf("building purl: %w", err)
	}

	return p.ToString(), nil
}

// Canonical parses a purl and returns its canonical form.
// It fails when the purl is invalid or carries a version.
// The url qualifiers are normalised like the plugins build them: without credentials,
// query or trailing slash, with a lower-cased scheme and host, and a "repository_url"
// naming the default registry of the type is left out. A purl set in a manifest and
// one inferred by a plugin then agree.
func Canonical(purl string) (string, error) {
	p, err := packageurl.FromString(purl)
	if err != nil {
		// The parser error quotes the purl, or one of its qualifiers, which may carry a
		// secret, so it is not wrapped.
		return "", fmt.Errorf("parsing purl %q: not a valid package url", redactQualifiers(purl))
	}

	if p.Version != "" {
		return "", fmt.Errorf("purl %q: %w", redactQualifiers(purl), ErrVersion)
	}

	if err := manifestPurlHoldsCredentials(purl, p); err != nil {
		return "", fmt.Errorf("purl %q: %w", redactQualifiers(purl), err)
	}

	qualifiers := make(packageurl.Qualifiers, 0, len(p.Qualifiers))
	for _, qualifier := range p.Qualifiers {
		if urlQualifiers[qualifier.Key] {
			value, err := canonicalQualifierURL(strings.ToLower(p.Type), qualifier.Key, qualifier.Value)
			if err != nil {
				return "", fmt.Errorf("purl %q: invalid %q qualifier", redactQualifiers(purl), qualifier.Key)
			}
			if value == "" {
				continue
			}
			qualifier.Value = value
		}
		qualifiers = append(qualifiers, qualifier)
	}
	p.Qualifiers = qualifiers

	if err := normalize(&p); err != nil {
		return "", fmt.Errorf("purl %q: not a valid package url", redactQualifiers(purl))
	}

	return p.ToString(), nil
}

// normalize normalizes a purl like packageurl-go does, then applies the PEP 503 name
// normalization to a pypi purl, which packageurl-go only applies in part, so every
// spelling of a project, such as "Foo.Bar" or "foo__bar", gives one identity.
func normalize(p *packageurl.PackageURL) error {
	if err := p.Normalize(); err != nil {
		return err
	}
	if p.Type == packageurl.TypePyPi {
		p.Name = strings.ToLower(pypiSeparators.ReplaceAllString(p.Name, "-"))
	}
	return nil
}

// manifestPurlHoldsCredentials returns an error when a purl written in a manifest may
// carry a secret or a local path that Canonical would not remove. Only known shapes
// are accepted:
//   - qualifier keys of the purl specification, so a parameter split from an
//     unencoded url query becomes an unknown key and is refused
//   - no unencoded "?" in the qualifiers, the start of such a query
//   - plain values for the qualifiers other than the url ones, checked by Canonical
//   - a namespace and a name holding neither a url nor credentials, and a plain
//     relative subpath, which a purl with a url qualifier may not have, as an
//     unencoded "#" in the url would start it.
func manifestPurlHoldsCredentials(raw string, p packageurl.PackageURL) error {
	if _, rest, found := strings.Cut(raw, "?"); found {
		qualifiers, _, _ := strings.Cut(rest, "#")
		if strings.Contains(qualifiers, "?") {
			return errQualifierCredentials
		}
		// An unencoded "&" in a url qualifier splits the rest of the url into a
		// qualifier of its own, which a known key, such as "tag", would let through:
		// nothing may follow a url qualifier written unencoded.
		unencodedURL := false
		for _, segment := range strings.Split(qualifiers, "&") {
			if unencodedURL {
				return errQualifierCredentials
			}
			key, value, _ := strings.Cut(segment, "=")
			if urlQualifiers[strings.ToLower(key)] && strings.Contains(value, "/") {
				unencodedURL = true
			}
		}
	}

	// The parser strips the leading "/" of a subpath, so an absolute path, such as
	// "#/home/alice", is told from the purl as written.
	if _, fragment, found := strings.Cut(raw, "#"); found {
		decoded, err := url.PathUnescape(fragment)
		if err != nil || strings.HasPrefix(decoded, "/") || strings.HasPrefix(decoded, "~") {
			return errQualifierCredentials
		}
	}

	hasURLQualifier := false
	for _, qualifier := range p.Qualifiers {
		// The key is not quoted: one split from an unencoded url query may be a token.
		if !manifestQualifierKeys[qualifier.Key] {
			return errors.New("unsupported qualifier, see the purl specification")
		}
		if urlQualifiers[qualifier.Key] {
			hasURLQualifier = true
		}
		if !urlQualifiers[qualifier.Key] && !isPlainQualifier(qualifier.Key, qualifier.Value) {
			return errQualifierCredentials
		}
	}

	if unsafePart(p.Namespace, true) || unsafePart(p.Name, false) {
		return errQualifierCredentials
	}

	// An unencoded "#" in a url qualifier starts the subpath, so a url fragment, which
	// may carry a key, would be published as one: no subpath with a url qualifier.
	if !plainSubpath.MatchString(p.Subpath) || hasURLQualifier && p.Subpath != "" || isLocalPath(p.Subpath) {
		return errQualifierCredentials
	}

	return nil
}

// FromRepoURL returns the purl of a git repository from any URL pointing to it:
// https, http, ssh or scp-like, with or without credentials, ".git" suffix or
// trailing slash. Repositories hosted on GitHub, GitLab or Bitbucket get their
// own purl type, any other one the generic type with a "vcs_url" qualifier, so
// every resource reading the same repository reports the same purl.
func FromRepoURL(repoURL string) (string, error) {
	vcsScheme, host, path, err := splitRepoURL(repoURL)
	if err != nil {
		return "", err
	}

	segments := strings.Split(path, "/")
	if len(segments) < 2 {
		return "", errors.New("repository url: missing owner or repository name")
	}

	name := segments[len(segments)-1]
	namespace := strings.Join(segments[:len(segments)-1], "/")

	if purlType, ok := repoHostTypes[host]; ok {
		return Build(purlType, namespace, name, nil)
	}

	return Build(packageurl.TypeGeneric, "", name, map[string]string{
		QualifierVCSURL: vcsScheme + "://" + host + "/" + path,
	})
}

// FromRepo returns the purl of the repository owner/repository served by the
// instance at baseURL. An empty baseURL means the public service of defaultHost.
// The scheme, port and path of baseURL are kept, so an instance served under a
// sub-path, such as https://example.com/gitea, gives the same purl as a git url of
// the repository.
func FromRepo(baseURL, defaultHost, owner, repository string) (string, error) {
	if owner == "" || repository == "" {
		return "", errors.New("missing owner or repository")
	}

	base := "https://" + defaultHost
	if baseURL != "" {
		u, err := url.Parse(baseURL)
		if err != nil || u.Host == "" || !allowedSchemes[strings.ToLower(u.Scheme)] || HidesCredentials(u) || misreadAuthority(u) {
			return "", errors.New("parsing the instance url")
		}
		// splitRepoURL normalizes the port as for any remote of the repository.
		base = strings.ToLower(u.Scheme) + "://" + u.Host
		// The escaped path keeps an encoded delimiter, such as "%3F", encoded, so it is
		// not read as a query or a fragment of the url composed below, which refuses it.
		if path := strings.Trim(u.EscapedPath(), "/"); path != "" {
			base += "/" + path
		}
	}

	return FromRepoURL(base + "/" + owner + "/" + repository)
}

// RepositoryURL returns the value of the "repository_url" qualifier for a package
// served by registry: the registry url without credentials, query or trailing slash,
// with a lower-cased scheme and host. It returns an empty string, so no qualifier,
// when registry is empty or is one of the default registries of the package type,
// compared whatever their scheme.
//
// It fails with ErrInvalidRepositoryURL when registry is not a url, so a private
// registry is never mistaken for the default one: the caller then reports no purl.
func RepositoryURL(registry string, defaultRegistries ...string) (string, error) {
	if strings.TrimSpace(registry) == "" {
		return "", nil
	}

	got := canonicalURL(registry)
	if got == "" {
		return "", ErrInvalidRepositoryURL
	}

	for _, defaultRegistry := range defaultRegistries {
		if withoutScheme(got) == withoutScheme(canonicalURL(defaultRegistry)) {
			return "", nil
		}
	}

	return got, nil
}

// DefaultRepositories returns the urls of the default registry of a purl type, to
// pass to RepositoryURL.
func DefaultRepositories(purlType string) []string {
	return slices.Clone(defaultRepositories[purlType])
}

// RoutesBeyondPath reports whether a registry url carries routing that a purl, which
// keeps only its decoded path, would lose: a query or a fragment, which may select
// another feed or revision of the same registry path, or an escaped "/", which a
// registry may route apart from a real one. A plugin gives no purl for such a url, so
// two feeds never share one identity; a manifest "purl" can still name the package.
// A url that cannot be parsed is left to RepositoryURL, which refuses it.
func RoutesBeyondPath(registry string) bool {
	registry = strings.TrimSpace(registry)
	u, err := url.Parse(registry)
	if err != nil {
		return false
	}
	// The url as written is searched, not its parsed path: url.Parse drops the raw
	// path of a url it would encode otherwise, such as a Bazel template holding
	// "{module}", and an escaped "/" with it.
	beforeQuery, _, _ := strings.Cut(registry, "?")
	beforeQuery, _, _ = strings.Cut(beforeQuery, "#")
	return u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		strings.Contains(strings.ToLower(beforeQuery), "%2f")
}

// withoutScheme returns a url without its scheme.
func withoutScheme(u string) string {
	if _, after, found := strings.Cut(u, "://"); found {
		return after
	}
	return u
}

// canonicalURL returns a url without credentials, query, fragment, trailing slash or
// default port, 80 for http and 443 for https, and with a lower-cased scheme and host.
// A url without scheme is taken as https. Any other port, such as 443 over http or
// 8443 over https, is kept. It returns an empty string for a url checkURL refuses.
func canonicalURL(raw string) string {
	u, ok := checkURL(raw)
	if !ok {
		return ""
	}

	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	if port := u.Port(); u.Scheme == schemeHTTPS && port == "443" || u.Scheme == schemeHTTP && port == "80" {
		u.Host = strings.TrimSuffix(u.Host, ":"+port)
	}
	// Only literal trailing slashes are trimmed, from the escaped path, so an escaped
	// "/", which a registry may route apart from a real one, stays escaped.
	escaped := strings.TrimRight(u.EscapedPath(), "/")
	path, err := url.PathUnescape(escaped)
	if err != nil {
		return ""
	}
	u.Path, u.RawPath = path, escaped

	return u.String()
}

// checkURL parses a registry url or a url qualifier, refusing any shape that may hide
// a secret or name the machine running Updatecli: whitespace or control characters,
// a scheme outside allowedSchemes, a host that is not a remote one, or credentials
// left outside the userinfo. A url without scheme, such as a registry host, is read
// as https. The url returned still holds its userinfo, query and fragment.
func checkURL(raw string) (*url.URL, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || hasSpaceOrControl(raw) {
		return nil, false
	}

	withoutScheme := !strings.Contains(raw, "://")
	if withoutScheme {
		if schemeWithoutSlashes.MatchString(raw) {
			return nil, false
		}
		raw = "https://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || !allowedSchemes[strings.ToLower(u.Scheme)] || HidesCredentials(u) || !remoteHost(u.Hostname()) || misreadAuthority(u) {
		return nil, false
	}

	// A value without scheme is a registry host, such as "ghcr.io" or "registry:5000",
	// only when its host is a qualified name, an address, or has a port: otherwise it
	// is more likely a relative path, such as "vendor/crates-index".
	if withoutScheme && !strings.Contains(u.Hostname(), ".") && net.ParseIP(u.Hostname()) == nil && u.Port() == "" {
		return nil, false
	}

	// A decoded path holding a query, fragment or parameter separator, or a "%" left
	// by double encoding, may hide a token.
	if strings.ContainsAny(u.Path, "?#;%") || hasSpaceOrControl(u.Path) {
		return nil, false
	}

	return u, true
}

// canonicalQualifierURL returns the canonical value of a url qualifier of a purl of
// type purlType, or an empty string when it names the default registry of the type.
// A value written without scheme, such as a docker or oci registry, stays without.
// A url with a query or a fragment is refused: in a manifest purl, a query may have
// been split into other qualifiers, and either may carry a token.
func canonicalQualifierURL(purlType, key, raw string) (string, error) {
	u, ok := checkURL(raw)
	if !ok || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errQualifierCredentials
	}

	got := canonicalURL(raw)
	if got == "" {
		return "", errQualifierCredentials
	}

	if key == QualifierRepositoryURL {
		for _, defaultRepository := range defaultRepositories[purlType] {
			if withoutScheme(got) == withoutScheme(canonicalURL(defaultRepository)) {
				return "", nil
			}
		}
	}

	// A git repository url gets the identity FromRepoURL gives it, so a declared
	// "git+ssh://git@host/org/repo.git" and an inferred remote of the same repository
	// agree.
	if key == QualifierVCSURL && !strings.EqualFold(u.Scheme, "oci") {
		repoURL := strings.TrimSpace(raw)
		if !strings.Contains(repoURL, "://") {
			repoURL = "https://" + repoURL
		}
		vcsScheme, host, path, err := splitRepoURL(repoURL)
		if err != nil || path == "" {
			return "", errQualifierCredentials
		}
		return vcsScheme + "://" + host + "/" + path, nil
	}

	if !strings.Contains(raw, "://") {
		got = withoutScheme(got)
	}

	return got, nil
}

// webPort returns the port of a http(s) url when it is not the default one of its
// scheme, so repositories of forge instances served on different ports keep distinct
// identities. The port of any other scheme, such as ssh, is not a web port and is
// left out, so a ssh and a https remote of a repository agree.
func webPort(scheme, port string) string {
	switch strings.TrimPrefix(strings.ToLower(scheme), "git+") {
	case schemeHTTPS:
		if port != "443" {
			return port
		}
	case schemeHTTP:
		if port != "80" {
			return port
		}
	}
	return ""
}

// redactQualifiers returns what an error may show of a purl: its type only, such as
// "pkg:npm/...", as any other part, encoded once or more, may carry a secret. A value
// that does not start with a purl type is hidden entirely.
func redactQualifiers(purl string) string {
	rest, found := strings.CutPrefix(strings.TrimSpace(purl), "pkg:")
	if !found {
		return "<hidden>"
	}
	purlType, _, hasSlash := strings.Cut(rest, "/")
	if !hasSlash || !purlTypePattern.MatchString(purlType) {
		return "<hidden>"
	}
	return "pkg:" + purlType + "/..."
}

// splitRepoURL returns the "vcs_url" scheme, the lower-cased host and the repository
// path of a git url, without credentials, default or non-web port (see webPort),
// ".git" suffix, or leading and trailing slashes.
// The scheme is "git+https", so the http(s) and ssh remotes of a repository agree,
// except for a http url on port 443: "git+https" would make that port the default one
// and drop it from the canonical form, so it stays "git+http" to keep it.
// It refuses a url that may hide a secret or name the machine running Updatecli,
// whose path would publish the local layout. Errors never quote the url.
func splitRepoURL(repoURL string) (vcsScheme, host, path string, err error) {
	raw := strings.TrimSpace(repoURL)
	if raw == "" {
		return "", "", "", errors.New("empty repository url")
	}
	if hasSpaceOrControl(raw) {
		return "", "", "", errors.New("repository url: unsupported format")
	}

	raw = strings.TrimPrefix(raw, "git+")

	// scp-like syntax, such as git@github.com:owner/repo.git
	if !strings.Contains(raw, "://") {
		before, after, found := strings.Cut(raw, ":")
		// "[user@]host:path": a "/" in the host or an "@" in the first path segment
		// means credentials without scheme, such as "user:token@host/path", and a
		// "::" a git remote helper, such as "ext::command".
		// The host must also be a fully qualified name or an address: a single label,
		// such as "file" in "file:/home/alice/repo", is more likely a local path.
		firstSegment, _, _ := strings.Cut(after, "/")
		hostPart := before[strings.LastIndex(before, "@")+1:]
		if !found || strings.Contains(before, "/") || strings.Contains(firstSegment, "@") || strings.HasPrefix(after, ":") ||
			(!strings.Contains(hostPart, ".") && net.ParseIP(hostPart) == nil) {
			return "", "", "", errors.New("repository url: unsupported format")
		}
		raw = "ssh://" + before + "/" + after
	}

	u, err := url.Parse(raw)
	if err != nil {
		// url.Parse errors quote a piece of the url, such as the bad port, which may
		// be part of a token, so neither the url nor the error is shown.
		return "", "", "", errors.New("parsing repository url")
	}

	if HidesCredentials(u) {
		return "", "", "", errInURLCredentials
	}

	if u.Opaque != "" || !allowedSchemes[strings.ToLower(u.Scheme)] || misreadAuthority(u) {
		return "", "", "", errors.New("repository url: unsupported scheme")
	}

	host = strings.ToLower(u.Hostname())
	if !remoteHost(host) {
		return "", "", "", errors.New("repository url: a local or missing host has no package url")
	}

	// An IPv6 address keeps its brackets, so the url stays valid.
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}

	vcsScheme = "git+https"
	if port := webPort(u.Scheme, u.Port()); port != "" {
		host += ":" + port
		if port == "443" {
			vcsScheme = "git+http"
		}
	}

	// A decoded path holding a query, fragment or parameter separator, or a "%" left
	// by double encoding, may hide a token.
	if strings.ContainsAny(u.Path, "?#;%") || hasSpaceOrControl(u.Path) {
		return "", "", "", errors.New("repository url: unsupported path")
	}

	path = strings.Trim(u.Path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.Trim(path, "/")

	return vcsScheme, host, path, nil
}

// HidesCredentials reports whether a parsed url carries credentials outside its
// userinfo, which removing the userinfo would not remove. A password or token holding
// an unescaped "/", "?" or "#" ends the authority early, so its start is read as the
// host and its remainder, with the "@host", falls into the path, query or fragment.
// An "@", escaped or not, in any part but the userinfo is taken as such a remainder.
func HidesCredentials(u *url.URL) bool {
	for _, part := range []string{u.Host, u.Path, u.RawPath, u.Opaque, u.RawQuery, u.Fragment, u.RawFragment} {
		if hasAt(part) {
			return true
		}
	}
	return false
}

// isLocalPath reports whether a relative path given in a purl points outside it, to
// a home or parent directory: a leading "/" or "~", a "." or ".." segment, or "//".
func isLocalPath(path string) bool {
	if path == "" {
		return false
	}
	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") || strings.Contains(path, "//") {
		return true
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

// isPlainQualifier reports whether the value of a qualifier other than a url one is
// plain: a checksum, or a value of plainValue that is not a local path. A path is
// told by a leading "/" or "~", a ".." segment, or any "/" outside "platform".
func isPlainQualifier(key, value string) bool {
	if key == "checksum" {
		return checksumValue.MatchString(value)
	}
	if !plainValue.MatchString(value) || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "~") ||
		strings.Contains(value, "//") || slices.Contains(strings.Split(value, "/"), "..") {
		return false
	}
	// Only "platform", such as "linux/amd64", holds a "/": elsewhere it is a path.
	return key == "platform" || !strings.Contains(value, "/")
}

// unsafePart reports whether a purl namespace or name may carry a secret or a local
// path: a url, an "@", a query, fragment or parameter separator, a ":" or "\\" as in
// a drive path or credentials, a leading "~" or a ".." segment, whitespace or
// control characters, in clear or percent-encoded, as when a path holds "%3F" or is
// encoded twice. A namespace may start with an "@", the npm scope, as in "@updatecli".
func unsafePart(part string, namespace bool) bool {
	if namespace {
		part = strings.TrimPrefix(part, "@")
	}
	lower := strings.ToLower(part)
	return strings.Contains(part, "://") || hasAt(part) || strings.ContainsAny(part, "?#&=;%:\\") ||
		strings.Contains(lower, "%3f") || strings.Contains(lower, "%23") || hasSpaceOrControl(part) ||
		strings.HasPrefix(part, "~") || slices.Contains(strings.Split(part, "/"), "..")
}

// RemoteHost reports whether a host, without port, names a remote machine, so a
// package it serves can be identified. See remoteHost.
func RemoteHost(host string) bool {
	return remoteHost(host)
}

// misreadAuthority reports whether a url is another url given "https://" in front of
// it, such as "https://file:///home/alice": its scheme is then read as a host with an
// empty port, and its path starts with "//".
func misreadAuthority(u *url.URL) bool {
	return strings.HasSuffix(u.Host, ":") || strings.HasPrefix(u.Path, "//")
}

// remoteHost reports whether a host names a remote machine. It refuses an empty host,
// the machine running Updatecli in any spelling ("localhost", "localhost.", a loopback
// or unspecified address, a short, decimal or hexadecimal IPv4 form a resolver may
// read as one, its own hostname or interface address, an mDNS "*.local" name or a
// "*.localdomain" one), a single letter, read as a Windows drive, and "." or "..".
func remoteHost(host string) bool {
	host = strings.ToLower(host)
	if host == "" || len(host) == 1 || strings.HasSuffix(host, ".") || localHostNames[host] ||
		host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localdomain") {
		return false
	}

	machineNames, machineAddresses := thisMachine()
	if machineNames[host] {
		return false
	}

	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() || machineAddresses[ip.String()] {
			return false
		}
		// An IPv4-compatible address, such as "::127.0.0.1", embeds an IPv4 one.
		if ip16 := ip.To16(); ip.To4() == nil && ip16[:12].Equal(make(net.IP, 12)) {
			embedded := ip16[12:]
			return !embedded.IsLoopback() && !embedded.IsUnspecified()
		}
		return true
	}

	numeric := true
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return false
		}
		for _, r := range label {
			if !isHostRune(r) {
				return false
			}
		}
		if !isNumericLabel(label) {
			numeric = false
		}
	}

	return !numeric
}

// thisMachine returns the names and addresses of the machine running Updatecli: its
// hostname, with and without domain, and the addresses of its network interfaces. A
// url naming one of them reads a local path. They are read once.
var thisMachine = sync.OnceValues(func() (map[string]bool, map[string]bool) {
	names := map[string]bool{}
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		hostname = strings.ToLower(strings.TrimSuffix(hostname, "."))
		names[hostname] = true
		short, _, _ := strings.Cut(hostname, ".")
		names[short] = true
	}

	addresses := map[string]bool{}
	if interfaceAddresses, err := net.InterfaceAddrs(); err == nil {
		for _, address := range interfaceAddresses {
			if ipNet, ok := address.(*net.IPNet); ok {
				addresses[ipNet.IP.String()] = true
			}
		}
	}

	return names, addresses
})

// isHostRune reports whether r may appear in a lower-cased host name label.
func isHostRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_'
}

// isNumericLabel reports whether a host label is a decimal or hexadecimal number,
// as in the IPv4 forms "127.1", "2130706433" or "0x7f.1".
func isNumericLabel(label string) bool {
	if hex, found := strings.CutPrefix(label, "0x"); found {
		return hex == "" || strings.Trim(hex, "0123456789abcdef") == ""
	}
	return strings.Trim(label, "0123456789") == ""
}

// hasSpaceOrControl reports whether s holds whitespace or a control character, which
// no url Updatecli publishes holds.
func hasSpaceOrControl(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0
}

// hasAt reports whether a url part holds an "@", escaped or not.
func hasAt(part string) bool {
	return strings.Contains(part, "@") || strings.Contains(strings.ToLower(part), "%40")
}

// qualifiersFromMap returns the qualifiers sorted by key, as the purl
// specification requires for a canonical purl.
func qualifiersFromMap(m map[string]string) packageurl.Qualifiers {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	qualifiers := make(packageurl.Qualifiers, 0, len(keys))
	for _, key := range keys {
		qualifiers = append(qualifiers, packageurl.Qualifier{Key: key, Value: m[key]})
	}

	return qualifiers
}
