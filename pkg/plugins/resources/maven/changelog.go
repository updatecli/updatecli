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
	"strings"
	"time"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
	githubChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/github/v3"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
	"golang.org/x/text/encoding/ianaindex"
)

// project describes the part of a pom file the changelog needs.
type project struct {
	SCM struct {
		URL                 string `xml:"url"`
		Connection          string `xml:"connection"`
		DeveloperConnection string `xml:"developerConnection"`
	} `xml:"scm"`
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
// found wins. It returns an empty url when none of the pom files declares a
// source control url.
func (m *Maven) sourceControlURL(version string) (string, error) {
	var errs []error

	for _, metadataHandler := range m.metadataHandlers {
		pom, err := m.pomURL(metadataHandler.GetMetadataURL(), version)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		body, err := m.fetchPOM(pom)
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

		var pomProject project
		if err := decodePOM(body, &pomProject); err != nil {
			errs = append(errs, fmt.Errorf("decoding %s: %w", redact.URL(pom), err))
			continue
		}

		return pomProject.scmURL(), nil
	}

	return "", errors.Join(errs...)
}

// pomFetchTimeout bounds one pom file request and body read. It is a variable so
// tests can exercise a stalled response without waiting thirty seconds.
var pomFetchTimeout = 30 * time.Second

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

// searchGitHubReleases retrieves the release notes between two versions of a
// GitHub repository. It is a variable so the tests can stub the GitHub API.
var searchGitHubReleases = func(owner, repository, from, to string) (result.Changelogs, error) {
	changelog := githubChangelog.Changelog{
		Owner:      owner,
		Repository: repository,
	}

	return changelog.Search(from, to)
}

// httpsScheme is the scheme of the forge urls the changelog lookups use.
const httpsScheme = "https"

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
