package gomodule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// ErrNoVersionNewerThanPseudo is returned when the version filter starts from a pseudo version
// and no version newer than that pseudo version is published yet.
var ErrNoVersionNewerThanPseudo = errors.New("no version newer than the pseudo version")

// operatorSpacing matches a semver constraint operator followed by spaces.
var operatorSpacing = regexp.MustCompile(`([<>=!~^]+)\s+`)

// versionInfo represents the structure of the version information returned by the Go proxy API.
type versionInfo struct {
	Version string `json:"Version"`
	Time    string `json:"Time"`
}

// GetVersions fetch all versions of a Golang module
func (g *GoModule) versions(ctx context.Context) (v string, err error) {

	var GOPROXY string
	if g.Spec.Proxy != "" {
		GOPROXY = g.Spec.Proxy
	} else if os.Getenv("GOPROXY") != "" {
		GOPROXY = os.Getenv("GOPROXY")
	} else {
		GOPROXY = goModuleDefaultProxy
	}

	// Tracks proxies which do publish versions for that module but none matching the age
	// filter, so that a running cooldown isn't reported as a missing module.
	heldBackByAge := false

	// pseudoVersion is set when the version filter looks for a version newer than a pseudo version.
	pseudoVersion := pseudoVersionLowerBound(g.versionFilter)

	// Tracks proxies which serve that module but nothing newer than the pseudo version,
	// as another proxy listed in GOPROXY may already serve a newer one.
	noVersionNewerThanPseudo := false
	noReleaseDate := false

	for _, proxy := range strings.Split(GOPROXY, ",") {
		proxy = strings.TrimSpace(proxy)
		if !isSupportedGoProxy(proxy) {
			continue
		}

		publishedVersions, matchingVersions, discardedByAge, err := getVersionsFromProxy(ctx, g.webClient, proxy, g.Spec.Module, g.Spec.Age)
		if err != nil {
			log.Debugf("skipping proxy %q due to %v\n", proxy, err)
			continue
		}

		/*
			The module doesn't publish any version, so the only thing a Go proxy can report
			is the pseudo version of its latest commit.
			as explained on https://go.dev/ref/mod#goproxy-protocol
		*/
		if len(publishedVersions) == 0 {
			if !isLatestVersionFilter(g.versionFilter) && pseudoVersion == "" {
				log.Debugf("no version published for module %q on proxy %q\n", g.Spec.Module, proxy)
				continue
			}

			latestVersion, err := getLatestVersionFromProxy(ctx, g.webClient, proxy, g.Spec.Module)
			if err != nil {
				log.Debugf("skipping proxy %q due to %v\n", proxy, err)
				continue
			}

			if latestVersion.Version == "" {
				log.Debugf("no version published for module %q on proxy %q\n", g.Spec.Module, proxy)
				continue
			}

			if !isVersionMatchingAge(latestVersion, g.Spec.Age) {
				log.Debugf("ignoring version %q from proxy %q because it doesn't match the age filter\n", latestVersion.Version, proxy)
				heldBackByAge = true
				continue
			}

			// The latest commit must still be newer than the pseudo version the filter starts from.
			if pseudoVersion != "" {
				if _, err := g.versionFilter.Search([]string{latestVersion.Version}); err != nil {
					log.Debugf("ignoring version %q from proxy %q as it isn't newer than %q\n", latestVersion.Version, proxy, pseudoVersion)
					noVersionNewerThanPseudo = true
					continue
				}
			}

			log.Debugf("no version published for module %q on proxy %q, fallback to version %q\n", g.Spec.Module, proxy, latestVersion.Version)

			g.Version = version.Version{
				ParsedVersion:   latestVersion.Version,
				OriginalVersion: latestVersion.Version,
			}

			return latestVersion.Version, nil
		}

		/*
			The proxy lists versions but couldn't date any of them, such as when rate limited,
			so the age filter can't be applied. Another proxy may serve the dates.
		*/
		if len(matchingVersions) == 0 && len(discardedByAge) == 0 {
			log.Debugf("no release date retrieved for any version of module %q on proxy %q\n", g.Spec.Module, proxy)
			noReleaseDate = true
			continue
		}

		versions := versionNames(matchingVersions)

		/*
			A "latest" filter asks for the most recently published version, which the
			lexicographic sort below can't identify since "v1.9.0" sorts after "v1.10.0".
			Release dates are known whenever the age filter ran, so use them to fall back
			on the most recent version that isn't cooling down anymore.
		*/
		if isNewestVersionFilter(g.versionFilter) && !g.Spec.Age.IsZero() {
			newestVersion := newestPublishedVersion(matchingVersions)
			if newestVersion != "" {
				g.Version = version.Version{
					ParsedVersion:   newestVersion,
					OriginalVersion: newestVersion,
				}

				return newestVersion, nil
			}
		}

		semver.Sort(versions)
		g.Version, err = g.searchVersion(versions, pseudoVersion)
		if err != nil {
			/*
				Every version the version filter accepts may be outside the age window, such as
				with a filter starting from the current version while that version is too recent.
				That's an age hold rather than a missing version, so the source is skipped.
			*/
			if age.HeldBack(&g.versionFilter, discardedByAge) {
				log.Debugf("every version of module %q on proxy %q matching the version filter is filtered out by the age filter\n", g.Spec.Module, proxy)
				heldBackByAge = true
				continue
			}

			/*
				While no version passes the age filter, a version the filter matches may only
				lack a release date, such as when the proxy rate limits its requests, so the age
				filter can't check it. Another proxy may serve the date, otherwise the source is
				skipped, as when no version is dated.
			*/
			if len(versions) == 0 && age.MatchesUndated(&g.versionFilter, publishedVersions, discardedByAge) {
				log.Debugf("no release date retrieved for the versions of module %q on proxy %q matching the version filter\n", g.Spec.Module, proxy)
				noReleaseDate = true
				continue
			}

			if errors.Is(err, ErrNoVersionNewerThanPseudo) {
				log.Debugf("no version newer than %q for module %q on proxy %q\n", pseudoVersion, g.Spec.Module, proxy)
				noVersionNewerThanPseudo = true
				continue
			}

			// A previous proxy already holds back a version the filter matches, so it isn't missing
			if heldBackByAge {
				log.Debugf("skipping proxy %q due to %v\n", proxy, err)
				continue
			}
			return "", err
		}

		return g.Version.GetVersion(), nil

	}

	if heldBackByAge {
		return "", fmt.Errorf("%w for GO module %q", age.ErrNoVersionMatchingAge, g.Spec.Module)
	}

	if noVersionNewerThanPseudo {
		return "", fmt.Errorf("%w %q for GO module %q", ErrNoVersionNewerThanPseudo, pseudoVersion, g.Spec.Module)
	}

	// Like a cooldown, missing release dates skip rather than fail, as they did before
	if noReleaseDate {
		return "", fmt.Errorf("%w for GO module %q: no release date retrieved for any version, so the age filter can't be applied", age.ErrNoVersionMatchingAge, g.Spec.Module)
	}

	return "", fmt.Errorf("GO module %q not found on proxy %q", g.Spec.Module, GOPROXY)
}

// searchVersion returns the version matching the version filter.
//
// When the filter starts from a pseudo version, a release is preferred over a prerelease
// or a pseudo version, as "go get -u" does, and finding nothing newer than that pseudo
// version isn't an error but the expected state until a newer version is published.
func (g *GoModule) searchVersion(versions []string, pseudoVersion string) (version.Version, error) {
	if pseudoVersion == "" {
		return g.versionFilter.Search(versions)
	}

	releases := make([]string, 0, len(versions))
	for _, v := range versions {
		if semver.Prerelease(v) == "" {
			releases = append(releases, v)
		}
	}

	if foundVersion, err := g.versionFilter.Search(releases); err == nil {
		return foundVersion, nil
	}

	foundVersion, err := g.versionFilter.Search(versions)
	if errors.Is(err, version.ErrNoVersionFound) {
		return foundVersion, fmt.Errorf("%w %q for GO module %q", ErrNoVersionNewerThanPseudo, pseudoVersion, g.Spec.Module)
	}

	return foundVersion, err
}

// pseudoVersionLowerBound returns the pseudo version a semver version filter starts from,
// such as ">=0.0.0-20230215024106-420ad0987b9b", or an empty string.
func pseudoVersionLowerBound(versionfilter version.Filter) string {
	if versionfilter.Kind != version.SEMVERVERSIONKIND {
		return ""
	}

	// Operators may be separated from their version by spaces, such as "<= 1.2.3",
	// so they are joined back first to keep each field a single comparison.
	pattern := operatorSpacing.ReplaceAllString(versionfilter.Pattern, "$1")

	for _, field := range strings.FieldsFunc(pattern, func(r rune) bool {
		return r == ' ' || r == ',' || r == '|'
	}) {
		// Only lower bounds and exact versions, such as ">=", ">" or no operator, start the search.
		if strings.ContainsAny(field[:1], "<!~^") {
			continue
		}

		v := "v" + strings.TrimLeft(field, ">=v")
		if module.IsPseudoVersion(v) || module.IsZeroPseudoVersion(v) {
			return v
		}
	}

	return ""
}

// getFromProxy queries a Go module proxy endpoint and returns its raw response body.
// The endpoint is built by appending elems to the module path, as described on
// https://go.dev/ref/mod#goproxy-protocol
func getFromProxy(ctx context.Context, client httpclient.HTTPClient, proxy, module string, elems ...string) ([]byte, error) {
	// The module path is joined unescaped on purpose: its "/" separate path
	// segments, and the proxy protocol expects its "!" case encoding as is.
	// #nosec G125
	URL, err := url.JoinPath(
		sanitizeGoProxy(proxy),
		append([]string{sanitizeGoModuleNameForProxy(module)}, elems...)...)
	if err != nil {
		return nil, fmt.Errorf("building go module proxy url: %w", err)
	}

	// #nosec G704
	req, err := http.NewRequestWithContext(ctx, "GET", URL, nil)
	if err != nil {
		return nil, fmt.Errorf("building go module proxy request: %w", err)
	}

	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("querying go module proxy: %w", err)
	}

	defer res.Body.Close()
	if res.StatusCode >= 400 {
		/*
			A proxy answering with an error status isn't necessarily a problem, GOPROXY may
			list several proxies and the next one is expected to serve the module, so the
			details are only reported at debug level.
		*/
		log.Debugf("proxy %q returned HTTP %d (%s) for module %q\n", proxy, res.StatusCode, res.Status, module)

		body, err := httputil.DumpResponse(res, false)
		if err != nil {
			log.Debugf("failed to dump proxy response for %q: %v\n", proxy, err)
		} else {
			log.Debugf("\n%v\n", string(body))
		}

		return nil, fmt.Errorf("GO module %q not found on proxy %q", module, proxy)
	}

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("reading go module proxy response: %w", err)
	}

	return data, nil
}

// getVersionsFromProxy returns the versions of a Golang module published on a proxy.
//
// It returns both every published version and the subset matching the age filter, as
// telling "this module doesn't publish any version" from "every published version is
// still cooling down" requires very different handling from the caller.
// discardedByAge holds the versions with a known release date outside the age window.
// A version whose release date can't be retrieved isn't one of them, as the age filter
// can't be what discarded it.
// The matching subset carries release dates because the goproxy protocol doesn't
// guarantee any ordering of the published versions.
func getVersionsFromProxy(ctx context.Context, client httpclient.HTTPClient, proxy, module string, releaseAge age.Spec) (publishedVersions []string, matchingVersions []versionInfo, discardedByAge []string, err error) {
	data, err := getFromProxy(ctx, client, proxy, module, "@v", "list")
	if err != nil {
		return nil, nil, nil, err
	}

	// The response should be a list of version separated by \n
	// as explained on https://go.dev/ref/mod#goproxy-protocol
	dataStr := strings.TrimSpace(string(data))
	if dataStr == "" {
		return nil, nil, nil, nil
	}

	publishedVersions = strings.Split(dataStr, "\n")

	// Without an age filter there is no reason to pay for one request per version.
	if releaseAge.IsZero() {
		matchingVersions = make([]versionInfo, 0, len(publishedVersions))
		for _, v := range publishedVersions {
			matchingVersions = append(matchingVersions, versionInfo{Version: v})
		}

		return publishedVersions, matchingVersions, nil, nil
	}

	for _, v := range publishedVersions {
		vInfo, err := getVersionInfoFromProxy(ctx, client, proxy, module, v)
		if err != nil {
			log.Debugf("ignoring version %q from proxy %q due to %v\n", v, proxy, err)
			continue
		}

		if !isVersionMatchingAge(vInfo, releaseAge) {
			if releaseDateIsValid(vInfo) {
				discardedByAge = append(discardedByAge, vInfo.Version)
			}
			continue
		}

		matchingVersions = append(matchingVersions, vInfo)
	}

	return publishedVersions, matchingVersions, discardedByAge, nil
}

// getLatestVersionFromProxy returns the latest version of a Golang module from a proxy
func getLatestVersionFromProxy(ctx context.Context, client httpclient.HTTPClient, proxy, module string) (versionInfo, error) {
	data, err := getFromProxy(ctx, client, proxy, module, "@latest")
	if err != nil {
		return versionInfo{}, err
	}

	vInfo := versionInfo{}
	if err = json.Unmarshal(data, &vInfo); err != nil {
		return versionInfo{}, fmt.Errorf("something went wrong while parsing go module api data %q", err)
	}

	return vInfo, nil
}

// getVersionInfoFromProxy returns the version information of a Golang module from a proxy
func getVersionInfoFromProxy(ctx context.Context, client httpclient.HTTPClient, proxy, module, version string) (versionInfo, error) {
	data, err := getFromProxy(ctx, client, proxy, module, "@v", version+".info")
	if err != nil {
		return versionInfo{}, err
	}

	vInfo := versionInfo{}
	if err = json.Unmarshal(data, &vInfo); err != nil {
		return versionInfo{}, fmt.Errorf("something went wrong while parsing go module api data %q", err)
	}

	return vInfo, nil
}

// isLatestVersionFilter returns true if the version filter is looking for the latest version.
func isLatestVersionFilter(versionfilter version.Filter) bool {

	if versionfilter.Kind == version.LATESTVERSIONKIND {
		return true
	}

	if versionfilter.Kind == version.SEMVERVERSIONKIND && versionfilter.Pattern == "*" {
		return true
	}

	if versionfilter.Kind == version.SEMVERVERSIONKIND && versionfilter.Pattern == "" {
		return true
	}

	if versionfilter.Kind == version.SEMVERVERSIONKIND && versionfilter.Pattern == ">=0.0.0-0" {
		return true
	}

	return false
}

// isNewestVersionFilter returns true if the version filter asks for the most recently
// published version rather than for a version matching a pattern.
func isNewestVersionFilter(versionfilter version.Filter) bool {
	return versionfilter.Kind == version.LATESTVERSIONKIND &&
		versionfilter.Pattern == version.LATESTVERSIONKIND
}

// releaseDateIsValid returns true if the release date reported by the proxy can be parsed.
func releaseDateIsValid(v versionInfo) bool {
	_, err := time.Parse(time.RFC3339, v.Time)
	return err == nil
}

// isVersionMatchingAge returns true if a version falls inside the age window.
// Versions without a parsable release date are never considered as matching.
func isVersionMatchingAge(v versionInfo, releaseAge age.Spec) bool {
	if releaseAge.IsZero() {
		return true
	}

	releaseDate, err := time.Parse(time.RFC3339, v.Time)
	if err != nil {
		log.Debugf("ignoring version %q due to invalid release date %q: %v\n", v.Version, v.Time, err)
		return false
	}

	if releaseAge.Minimum != "" && releaseAge.IsOlderThan(releaseDate, nil) {
		log.Debugf("ignoring version %q because its age is below %q (released on %s)\n", v.Version, releaseAge.Minimum, releaseDate)
		return false
	}

	if releaseAge.Maximum != "" && releaseAge.IsNewerThan(releaseDate, nil) {
		log.Debugf("ignoring version %q because its age is above %q (released on %s)\n", v.Version, releaseAge.Maximum, releaseDate)
		return false
	}

	return true
}

// newestPublishedVersion returns the most recently published version among the provided
// ones, or an empty string when none of them carries a parsable release date.
func newestPublishedVersion(versions []versionInfo) string {
	newestVersion := ""
	newestReleaseDate := time.Time{}

	for _, v := range versions {
		releaseDate, err := time.Parse(time.RFC3339, v.Time)
		if err != nil {
			continue
		}

		if newestVersion == "" || releaseDate.After(newestReleaseDate) {
			newestVersion = v.Version
			newestReleaseDate = releaseDate
		}
	}

	return newestVersion
}

// versionNames returns the version strings of the provided version information.
func versionNames(versions []versionInfo) []string {
	names := make([]string, 0, len(versions))
	for _, v := range versions {
		names = append(names, v.Version)
	}

	return names
}
