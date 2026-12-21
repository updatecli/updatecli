package maven

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
	githubChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/github/v3"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
	"golang.org/x/text/encoding/ianaindex"
)

const (
	// httpsScheme is the scheme of the forge urls the changelog lookups use.
	httpsScheme = "https"
	// maxParentDepth bounds how many parent pom files are read to find an
	// inherited source control url, so a parent chain that loops ends.
	maxParentDepth = 3
)

var (
	// pomFetchTimeout bounds one pom file request and body read. It is a
	// variable so tests can exercise a stalled response without waiting thirty
	// seconds.
	pomFetchTimeout = 30 * time.Second

	// searchGitHubReleases retrieves the release notes between two versions of
	// a GitHub repository. It is a variable so the tests can stub the GitHub
	// API.
	searchGitHubReleases = func(owner, repository, from, to string) (result.Changelogs, error) {
		changelog := githubChangelog.Changelog{
			Owner:      owner,
			Repository: repository,
		}

		return changelog.Search(from, to)
	}
)

// project describes the part of a pom file the changelog needs.
type project struct {
	Parent parent `xml:"parent"`
	SCM    struct {
		URL                 string `xml:"url"`
		Connection          string `xml:"connection"`
		DeveloperConnection string `xml:"developerConnection"`
	} `xml:"scm"`
}

// parent identifies the parent pom file a project inherits from.
type parent struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
}

// declared reports whether the parent is fully identified, so its pom file can
// be located.
func (p parent) declared() bool {
	return strings.TrimSpace(p.GroupID) != "" &&
		strings.TrimSpace(p.ArtifactID) != "" &&
		strings.TrimSpace(p.Version) != ""
}

// scmURL returns the forge url of a project, preferring the web url over the
// git connections. Git connections are used when a project only declares
// those.
func (p project) scmURL() string {
	for _, candidate := range []string{
		p.SCM.URL,
		p.SCM.Connection,
		p.SCM.DeveloperConnection,
	} {
		if strings.TrimSpace(candidate) != "" {
			return candidate
		}
	}

	return ""
}

// Changelog returns the release notes of the forge hosting the project between
// two versions, or nil when the pom file declares no forge this resource
// supports.
func (m *Maven) Changelog(from, to string) *result.Changelogs {
	version := to
	if version == "" {
		// A target that reported no new version leaves the current one as the
		// only version known, whose pom file declares the same forge.
		version = from
	}
	if version == "" {
		return nil
	}

	scmURL, err := m.sourceControlURL(version)
	if err != nil {
		log.Debugf("retrieving the source control url of version %q: %s", version, err)
		return nil
	}
	if scmURL == "" {
		log.Debugf("no source control url found for version %q", version)
		return nil
	}

	return changelogFromVCSURL(scmURL, from, to)
}

// sourceControlURL returns the forge url declared by the pom file of a version.
// Repositories are tried in order, as the source does, and the first pom file
// found wins. A pom file without a source control url inherits the one of its
// parent, as Maven does, so the parent pom files are read from the same
// repository. It returns an empty url when none of them declares one.
func (m *Maven) sourceControlURL(version string) (string, error) {
	var errs []error

	for _, metadataHandler := range m.metadataHandlers {
		metadataURL := metadataHandler.GetMetadataURL()

		pom, err := m.pomURL(metadataURL, version)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		pomProject, err := m.readPOM(pom)
		if err != nil {
			var statusErr *httpStatusError

			// A version missing from one repository, such as a release only
			// published to a custom one, mustn't hide the next repository.
			if errors.As(err, &statusErr) && statusErr.notFound() {
				log.Debugf("no pom file for version %q at %s", version, redact.URL(pom))
				continue
			}

			errs = append(errs, err)
			continue
		}

		return m.inheritedSCMURL(metadataURL, pomProject), nil
	}

	return "", errors.Join(errs...)
}

// inheritedSCMURL returns the source control url of a project, or of the
// closest parent declaring one, reading at most maxParentDepth parent pom files.
// Only parents sharing the artifact's groupId are read: a shared parent from
// another project, such as spring-boot-starter-parent or the Apache parent,
// declares its own repository, whose releases aren't the artifact's.
// A parent that can't be read ends the lookup with an empty url: the artifact's
// own pom file was found, so the repository isn't failing for this version.
func (m *Maven) inheritedSCMURL(metadataURL string, pomProject project) string {
	for depth := 0; ; depth++ {
		if scmURL := pomProject.scmURL(); scmURL != "" {
			return scmURL
		}

		if depth == maxParentDepth || !pomProject.Parent.declared() {
			return ""
		}

		if strings.TrimSpace(pomProject.Parent.GroupID) != m.spec.GroupID {
			log.Debugf("not inheriting the source control url of the parent %s:%s from another group than %s",
				pomProject.Parent.GroupID, pomProject.Parent.ArtifactID, m.spec.GroupID)
			return ""
		}

		parentPOM, err := m.parentPOMURL(metadataURL, pomProject.Parent)
		if err != nil {
			log.Debugf("locating the parent pom file %s:%s:%s: %s",
				pomProject.Parent.GroupID, pomProject.Parent.ArtifactID, pomProject.Parent.Version, err)
			return ""
		}

		pomProject, err = m.readPOM(parentPOM)
		if err != nil {
			log.Debugf("reading the parent pom file: %s", err)
			return ""
		}
	}
}

// parentPOMURL returns the url of a parent pom file in the repository holding
// the given maven-metadata.xml file of the artifact.
func (m *Maven) parentPOMURL(metadataURL string, p parent) (string, error) {
	u, err := url.Parse(metadataURL)
	if err != nil {
		return "", err
	}

	artifactPath := path.Join(
		strings.ReplaceAll(m.spec.GroupID, ".", "/"),
		m.spec.ArtifactID,
		"maven-metadata.xml")

	root, found := strings.CutSuffix(u.Path, artifactPath)
	if !found {
		return "", fmt.Errorf("%s doesn't end with %s", redact.URL(metadataURL), artifactPath)
	}

	groupID := strings.TrimSpace(p.GroupID)
	artifactID := strings.TrimSpace(p.ArtifactID)
	version := strings.TrimSpace(p.Version)

	u.Path = path.Join(
		root,
		strings.ReplaceAll(groupID, ".", "/"),
		artifactID,
		version,
		fmt.Sprintf("%s-%s.pom", artifactID, version))

	return u.String(), nil
}

// readPOM retrieves and decodes a pom file.
func (m *Maven) readPOM(pomURL string) (project, error) {
	var pomProject project

	body, err := m.fetchPOM(pomURL)
	if err != nil {
		return pomProject, err
	}

	if err := decodePOM(body, &pomProject); err != nil {
		return pomProject, fmt.Errorf("decoding %s: %w", redact.URL(pomURL), err)
	}

	return pomProject, nil
}

// fetchPOM retrieves the content of a pom file. Credentials in the url are kept
// so the request is authenticated the same way as the source one.
func (m *Maven) fetchPOM(pomURL string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pomFetchTimeout)
	defer cancel()

	// #nosec G107 // the url is built from the repository the user configured
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pomURL, nil)
	if err != nil {
		return "", fmt.Errorf("requesting %s: %w", redact.URL(pomURL), err)
	}

	resp, err := m.webClient.Do(req)
	if err != nil {
		// The http client already masks the password of the url in its errors
		return "", fmt.Errorf("requesting %s: %w", redact.URL(pomURL), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", &httpStatusError{url: redact.URL(pomURL), statusCode: resp.StatusCode}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", redact.URL(pomURL), err)
	}

	return string(body), nil
}

// httpStatusError reports a pom file returning an error status code.
type httpStatusError struct {
	url        string
	statusCode int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("URL %q not found or in error, status %d", e.url, e.statusCode)
}

// notFound reports a version missing from a repository, as opposed to a
// repository failing.
func (e *httpStatusError) notFound() bool {
	return e.statusCode == http.StatusNotFound || e.statusCode == http.StatusGone
}

// decodePOM decodes a pom file, whose xml declaration may use a non utf-8
// charset.
func decodePOM(body string, pomProject *project) error {
	decoder := xml.NewDecoder(bytes.NewBufferString(body))

	decoder.CharsetReader = func(charset string, reader io.Reader) (io.Reader, error) {
		enc, err := ianaindex.IANA.Encoding(charset)
		if err != nil {
			return nil, err
		}
		if enc == nil {
			return nil, fmt.Errorf("no decoder found for: %s", charset)
		}
		return enc.NewDecoder().Reader(reader), nil
	}

	return decoder.Decode(pomProject)
}

// changelogFromVCSURL returns the release notes between two versions for a
// repository url on GitHub or a known Gitea compatible forge, such as
// Codeberg. It returns nil for any other host.
func changelogFromVCSURL(rawURL, from, to string) *result.Changelogs {
	normalized, err := normalizeVCSURL(rawURL)
	if err != nil {
		log.Debugf("normalizing source control url %q: %s", rawURL, err)
		return nil
	}

	u, err := url.Parse(normalized)
	if err != nil {
		log.Debugf("parsing source control url %q: %s", normalized, err)
		return nil
	}

	if strings.EqualFold(u.Hostname(), "github.com") {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			log.Debugf("source control url %q doesn't name a GitHub repository", rawURL)
			return nil
		}

		releases, err := searchGitHubReleases(parts[0], parts[1], from, to)
		if err != nil {
			log.Debugf("searching GitHub releases: %s", err)
		}

		if len(releases) == 0 {
			return nil
		}

		return &releases
	}

	// SearchRepository ignores hosts it doesn't know, so an unsupported forge
	// isn't queried.
	return giteaChangelog.SearchRepository(normalized, from, to)
}

// normalizeVCSURL turns the source control url variants found in pom files
// into an https url. It accepts the "scm:git:" prefix Maven defines, the
// "git+https://" and "ssh://git@host/" forms, and the scp-like
// "git@host:owner/repository.git" form.
func normalizeVCSURL(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)

	switch {
	case strings.HasPrefix(rawURL, "scm:git:"):
		rawURL = strings.TrimPrefix(rawURL, "scm:git:")
	case strings.HasPrefix(rawURL, "scm:"):
		rawURL = strings.TrimPrefix(rawURL, "scm:")
	}

	rawURL = strings.TrimPrefix(rawURL, "git+")

	// scp-like syntax, as used by Maven for "git@github.com:owner/repo.git"
	if !strings.Contains(rawURL, "://") {
		if host, path, found := strings.Cut(rawURL, ":"); found {
			if at := strings.LastIndex(host, "@"); at >= 0 {
				host = host[at+1:]
			}
			if host != "" && path != "" && !strings.Contains(host, "/") {
				rawURL = httpsScheme + "://" + host + "/" + strings.TrimPrefix(path, "/")
			}
		}
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	switch u.Scheme {
	case "http", "git", "ssh":
		u.Scheme = httpsScheme
	case httpsScheme:
	default:
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}

	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git")

	if u.Hostname() == "" {
		return "", fmt.Errorf("no host in %q", rawURL)
	}

	return u.String(), nil
}
