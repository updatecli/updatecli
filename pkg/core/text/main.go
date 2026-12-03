package text

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/hexops/gotextdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

type TextRetriever interface {
	ReadLine(location string, line int) (string, error)
	ReadAll(location string) (string, error)
	WriteToFile(content string, location string) error
	WriteLineToFile(lineContent, location string, lineNumber int) error
	FileExists(location string) bool
	SetHttpClient(client httpclient.HTTPClient)
}

// ErrNotFound is returned when an http/https url doesn't exist.
var ErrNotFound = errors.New("not found")

// httpStatusError reports an http/https url returning an error status code.
type httpStatusError struct {
	url        string
	statusCode int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("URL %q not found or in error, status %d", e.url, e.statusCode)
}

// Is reports a 404 or 410 status code as ErrNotFound.
func (e *httpStatusError) Is(target error) bool {
	return target == ErrNotFound && (e.statusCode == http.StatusNotFound || e.statusCode == http.StatusGone)
}

type Text struct {
	httpClient httpclient.HTTPClient
}

// readFromURL reads a text content from an http/https url
func (t *Text) readFromURL(url string, line int) (string, error) {
	if t.httpClient == nil {
		t.httpClient = httpclient.NewRetryClient()
	}
	// #nosec G107 // url is always "user-defined" so it's tainted by nature
	resp, err := t.httpClient.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	log.Debugf("HTTP GET to %q got a response with code %d", redact.URL(url), resp.StatusCode)
	if resp.StatusCode > 399 {
		log.Debugf("HTTP return code %d for URL %q", resp.StatusCode, redact.URL(url))
		return "", &httpStatusError{url: redact.URL(url), statusCode: resp.StatusCode}
	}

	// Only retrieve the specified line in memory if specified
	if line > 0 {
		log.Debugf("Reading line %d of the content returned from url %q", line, redact.URL(url))
		return getLine(bufio.NewReader(resp.Body), line), nil
	}

	// Otherwise retrieve the whole file content. Can be heavy.
	log.Debugf("Reading content returned from the url %q", redact.URL(url))
	bodyContent, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(bodyContent), nil
}

// readFromFile returns the full content of a file from the specified location
// such as a "file://" URL or a standard filesystem path (default)
func readFromFile(location string, line int) (string, error) {
	// Only retrieve the specified line in memory if specified
	if line > 0 {
		file, err := os.Open(location)
		if err != nil {
			return "", err
		}
		defer file.Close()

		return getLine(bufio.NewReader(file), line), nil
	}

	// Otherwise retrieve the whole file content. Can be heavy.
	fileContent, err := os.ReadFile(location)
	if err != nil {
		return "", err
	}

	return string(fileContent), nil
}

func getLine(reader io.Reader, line int) string {
	// Iterate over the lines in a buffered text content
	// until you find the correct (to avoid loading the file in memory in one shot)
	scanner := bufio.NewScanner(reader)
	scanner.Split(bufio.ScanLines)

	// Line number are 1-indexed
	currentLine := 1
	for scanner.Scan() {
		if currentLine == line {
			return scanner.Text()
		}
		currentLine++
	}

	return ""
}

// ReadAll reads text content from a location (URL or filepath).
// The location accepts multiple input strings: starting with either "http://",
// "https://", or file url "file://" or filepath (default)
func (t *Text) ReadAll(location string) (string, error) {
	if IsURL(location) {
		log.Debugf("URL detected for location %q", redact.URL(location))
		content, err := t.readFromURL(location, 0)
		if err != nil {
			return "", err
		}

		return content, err
	}

	// If it's not an URL, then it's a file path!
	filepath := location
	if strings.HasPrefix(location, "file://") {
		filepath = strings.TrimPrefix(filepath, "file://")
	}

	content, err := readFromFile(filepath, 0)
	if err != nil {
		return "", err
	}

	return content, err
}

// ReadLine reads the specified line of text from the specified location (URL or filepath).
// The location accepts multiple input strings: starting with either "http://",
// "https://", or file url "file://" or filepath (default)
func (t *Text) ReadLine(location string, line int) (string, error) {
	if IsURL(location) {
		content, err := t.readFromURL(location, line)
		if err != nil {
			return "", err
		}

		return content, err
	}

	// If it's not an URL, then it's a file path!
	filepath := location
	if strings.HasPrefix(location, "file://") {
		filepath = strings.TrimPrefix(filepath, "file://")
	}

	content, err := readFromFile(filepath, line)
	if err != nil {
		return "", err
	}

	return content, err
}

// Diff return a diff like string, comparing string A and string B
func Diff(from, to, originalFileContent, newFileContent string) string {
	edits := myers.ComputeEdits(span.URIFromPath(to), originalFileContent, newFileContent)
	diff := fmt.Sprint(gotextdiff.ToUnified(from, to, originalFileContent, edits))
	return diff
}

// Show return a string where each line start with a tabulation
// to increase visibility
func Show(content string) (result string) {
	result = result + "---\n"

	for _, line := range strings.Split(content, "\n") {
		result = result + "| " + line + "\n"
	}

	result = result + "---\n"

	return result
}

// IsURL tests if a string is a valid http URL
func IsURL(location string) bool {
	// A "manifest://" path names a file next to the manifest. It parses as a URL, and
	// would be fetched over the network whenever its first element contains a dot,
	// such as "manifest://../assets/file".
	if pathresolver.IsManifestPath(location) {
		return false
	}

	_, err := os.Stat(location)
	if err == nil {
		// If "location" is not an existing file, then let's try an URL
		// Note that we do not check error type: URL parsing will cover edge cases
		return false
	}

	url, err := url.ParseRequestURI(location)
	if err != nil {
		return false
	}

	address := net.ParseIP(url.Host)

	if address == nil {
		return strings.Contains(url.Host, ".")
	}

	return true
}

// WriteToFile write a string to a file
func (t *Text) WriteToFile(content string, location string) error {
	// If path is not absolute then we specify it to the current directory
	if !filepath.IsAbs(location) {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		location = filepath.Join(wd, location)
	}

	// Ensure the directory exists
	if err := os.MkdirAll(filepath.Dir(location), os.ModePerm); err != nil {
		return err
	}

	file, err := os.Create(location)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(content)
	if err != nil {
		return err
	}
	return nil
}

// WriteLineToFile writes 'lineContent' to the line number 'lineNumber' in the file at 'location'
func (t *Text) WriteLineToFile(lineContent, location string, lineNumber int) (err error) {
	// Get actual content of the file
	fileContent, err := t.ReadAll(location)
	if err != nil {
		return err
	}

	// Open the file
	file, err := os.OpenFile(location, os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	// Create the "write" data buffer
	datawriter := bufio.NewWriter(file)

	// Iterate over the lines in a buffered text content
	// until you find the correct line to write to
	scanner := bufio.NewScanner(strings.NewReader(fileContent))
	scanner.Split(bufio.ScanLines)

	// Line number are 1-indexed
	currentLine := 1
	for scanner.Scan() {
		if currentLine == lineNumber {
			_, _ = datawriter.WriteString(lineContent + "\n")
		} else {
			_, _ = datawriter.WriteString(scanner.Text() + "\n")
		}
		currentLine++
	}

	datawriter.Flush()
	return nil
}

func (t *Text) FileExists(location string) bool {
	if IsURL(location) {
		log.Debugf("URL detected for file %q", location)
		// Try to only get the first line of the remote URL
		_, err := t.readFromURL(location, 1)

		// No error means that the remote URL exists (1XX, 2XX or 3XX)
		return err == nil
	}

	// Not an URL: check that the specified exists or exit with error
	if _, err := os.Stat(location); err != nil {
		return false
	}

	return true
}

func (t *Text) SetHttpClient(client httpclient.HTTPClient) {
	t.httpClient = client
}
