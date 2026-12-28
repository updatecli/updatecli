package changelog

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	pep440 "github.com/aquasecurity/go-pep440-version"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/vprefix"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// SelectReleases orders and selects releases for the changelog: the releases
// after "from" up to and including "to", newest first.
//
// Releases are ordered the way the version filter compares versions, so that a
// release published out of order, such as a backport, lands where its version
// belongs. The regex kind keeps the API order, as source selection does.
func SelectReleases[T any](releases []T, tag func(T) string, filter version.Filter, from, to string) []T {
	order, err := versionOrderFor(filter, from, to)
	switch {
	case errors.Is(err, errUnsupportedKind):
		if to == "" {
			return nil
		}
		log.Debugf("changelog for version kind %q only includes release %q", filter.Kind, to)
		return filterReleases(releases, tag, to, to)
	case err != nil:
		log.Debugf("failed to order changelog releases: %s", err)
		return nil
	case order == nil:
		return filterReleases(releases, tag, from, to)
	}

	type parsedRelease struct {
		release T
		version any
	}
	var parsed []parsedRelease
	for _, release := range releases {
		// Releases whose tag isn't a version of this kind are left out.
		if v, ok := order.parse(tag(release)); ok {
			parsed = append(parsed, parsedRelease{release: release, version: v})
		}
	}
	sort.SliceStable(parsed, func(i, j int) bool {
		return order.compare(parsed[i].version, parsed[j].version) > 0
	})
	results := make([]T, len(parsed))
	for i, release := range parsed {
		results[i] = release.release
	}
	return filterReleases(results, tag, from, to)
}

// errUnsupportedKind reports a version kind the changelog can't order releases by.
var errUnsupportedKind = errors.New("unsupported version kind")

// versionOrder parses release tags into versions and compares them.
type versionOrder struct {
	// parse returns the version a tag holds, and false for a tag that holds none.
	parse func(tag string) (any, bool)
	// compare returns a negative number when a is older than b, and a positive one when newer.
	compare func(a, b any) int
}

// versionOrderFor returns how the version filter orders versions, or nil to keep
// the API order.
func versionOrderFor(filter version.Filter, from, to string) (*versionOrder, error) {
	switch filter.Kind {
	case version.SEMVERVERSIONKIND, version.REGEXSEMVERVERSIONKIND:
		parseVersion := semver.NewVersion
		if filter.Strict {
			parseVersion = semver.StrictNewVersion
		}
		extract, err := tagExtractor(filter, filter.Kind == version.REGEXSEMVERVERSIONKIND)
		if err != nil {
			return nil, err
		}
		return semverOrder(extract, parseVersion), nil

	case "", version.LATESTVERSIONKIND:
		if !looksLikeSemver(from) || !looksLikeSemver(to) {
			return nil, nil
		}
		return semverOrder(func(tag string) (string, bool) { return tag, true }, semver.NewVersion), nil

	case version.REGEXVERSIONKIND:
		// Regex filters keep the API order used by source selection.
		return nil, nil

	case version.LEXVERSIONKIND:
		return &versionOrder{
			parse:   func(tag string) (any, bool) { return tag, true },
			compare: func(a, b any) int { return strings.Compare(a.(string), b.(string)) },
		}, nil

	case version.TIMEVERSIONKIND, version.REGEXTIMEVERSIONKIND:
		layout := filter.Pattern
		if layout == "" {
			layout = "2006-01-02"
		}
		extract, err := tagExtractor(filter, filter.Kind == version.REGEXTIMEVERSIONKIND)
		if err != nil {
			return nil, err
		}
		return &versionOrder{
			parse: func(tag string) (any, bool) {
				value, ok := extract(tag)
				if !ok {
					return nil, false
				}
				t, err := time.Parse(layout, value)
				return t, err == nil
			},
			compare: func(a, b any) int { return a.(time.Time).Compare(b.(time.Time)) },
		}, nil

	case version.PEP440VERSIONKIND:
		return &versionOrder{
			parse: func(tag string) (any, bool) {
				v, err := pep440.Parse(tag)
				return v, err == nil
			},
			compare: func(a, b any) int { return a.(pep440.Version).Compare(b.(pep440.Version)) },
		}, nil
	}

	return nil, errUnsupportedKind
}

// partialVersion matches versions with fewer than three parts, such as v1 or 1.2.
var partialVersion = regexp.MustCompile(`^v?\d+(\.\d+){0,2}$`)

// looksLikeSemver reports whether a version, read without a version filter, is
// meant as a semantic version: a strict one, or a partial one such as v1.2.
// Lenient parsing would accept more, but it reads a date tag such as 2026-01-02
// as version 2026.0.0 with a pre-release.
func looksLikeSemver(v string) bool {
	if _, err := semver.StrictNewVersion(strings.TrimPrefix(v, "v")); err == nil {
		return true
	}
	return partialVersion.MatchString(v)
}

func semverOrder(extract func(string) (string, bool), parseVersion func(string) (*semver.Version, error)) *versionOrder {
	return &versionOrder{
		parse: func(tag string) (any, bool) {
			value, ok := extract(tag)
			if !ok {
				return nil, false
			}
			v, err := parseVersion(value)
			return v, err == nil
		},
		compare: func(a, b any) int { return a.(*semver.Version).Compare(b.(*semver.Version)) },
	}
}

// tagExtractor returns the value a regex kind reads from a tag: the tag after the
// filter's replacement, then the regex's first group. Without useRegex, tags are
// used as they are, as the other kinds do.
func tagExtractor(filter version.Filter, useRegex bool) (func(string) (string, bool), error) {
	if !useRegex {
		return func(tag string) (string, bool) { return tag, true }, nil
	}

	versionRegex, err := regexp.Compile(filter.Regex)
	if err != nil {
		return nil, fmt.Errorf("compiling version regex: %w", err)
	}
	var replaceRegex *regexp.Regexp
	if filter.ReplaceAll.Pattern != "" {
		replaceRegex, err = regexp.Compile(filter.ReplaceAll.Pattern)
		if err != nil {
			return nil, fmt.Errorf("compiling replacement regex: %w", err)
		}
	}

	return func(tag string) (string, bool) {
		value := tag
		if replaceRegex != nil {
			value = replaceRegex.ReplaceAllString(value, filter.ReplaceAll.Replacement)
		}
		matches := versionRegex.FindStringSubmatch(value)
		if len(matches) < 2 {
			return "", false
		}
		return matches[1], true
	}, nil
}

// filterReleases selects the releases after "from" up to and including "to",
// from releases ordered newest first.
func filterReleases[T any](releases []T, tag func(T) string, from, to string) []T {
	if from == "" && to == "" {
		// Without either version there is no range, and returning every release would flood the changelog.
		return nil
	}

	fromIndex := slices.IndexFunc(releases, func(r T) bool { return vprefix.Equal(tag(r), from) })
	toIndex := slices.IndexFunc(releases, func(r T) bool { return vprefix.Equal(tag(r), to) })

	if to == "" {
		if fromIndex < 0 {
			return nil
		}
		return releases[fromIndex : fromIndex+1]
	}
	if toIndex < 0 {
		return nil
	}
	if from == "" {
		// Without a current version, listing every older release could flood the changelog.
		return releases[toIndex : toIndex+1]
	}
	if fromIndex < 0 {
		log.Debugf("release version %q not found, returning only %q", from, to)
		return releases[toIndex : toIndex+1]
	}
	if fromIndex <= toIndex {
		// Same version, or a downgrade, which matches the GitHub changelog fallback.
		return releases[fromIndex : fromIndex+1]
	}
	return releases[toIndex:fromIndex]
}
