package language

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

// changelogTimeout bounds the go.dev request made to build a changelog range
const changelogTimeout = 30 * time.Second

// Changelog returns a link to the release notes of every Golang version
// after "from" up to and including "to".
func (l *Language) Changelog(from, to string) *result.Changelogs {

	var err error

	if from == "" && to == "" {
		return nil
	}

	// Parse the target version (to) for changelog generation
	toVersion, err := semver.NewVersion(to)
	if err != nil {
		log.Errorf("failing parsing to version %q - %q",
			to, err)
		return nil
	}

	if changelogs := l.changelogRange(from, toVersion); changelogs != nil {
		return changelogs
	}

	return &result.Changelogs{changelogEntry(toVersion)}
}

// changelogRange returns one entry per stable Golang version between from
// (excluded) and to (included), or nil when the range can't be resolved.
func (l *Language) changelogRange(from string, toVersion *semver.Version) *result.Changelogs {
	if from == "" {
		return nil
	}

	fromVersion, err := semver.NewVersion(from)
	if err != nil {
		log.Debugf("ignoring changelog range, failing parsing from version %q - %q", from, err)
		return nil
	}

	if !fromVersion.LessThan(toVersion) {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), changelogTimeout)
	defer cancel()

	versions, err := l.stableVersions(ctx)
	if err != nil {
		log.Debugf("ignoring changelog range, failing to retrieve Golang versions: %s", err)
		return nil
	}

	var inRange []*semver.Version
	for _, v := range versions {
		parsed, err := semver.NewVersion(v)
		if err != nil {
			continue
		}
		if parsed.GreaterThan(fromVersion) && !parsed.GreaterThan(toVersion) {
			inRange = append(inRange, parsed)
		}
	}

	if len(inRange) == 0 {
		return nil
	}

	sort.Sort(semver.Collection(inRange))

	// With an age filter, to may not be listed on go.dev yet, keep its entry anyway
	if !inRange[len(inRange)-1].Equal(toVersion) {
		inRange = append(inRange, toVersion)
	}

	changelogs := make(result.Changelogs, 0, len(inRange))
	for _, v := range inRange {
		changelogs = append(changelogs, changelogEntry(v))
	}

	return &changelogs
}

// changelogEntry returns the release notes link for a single Golang version
func changelogEntry(v *semver.Version) result.Changelog {
	if v.Patch() == 0 {
		url := fmt.Sprintf("https://go.dev/doc/go%d.%d", v.Major(), v.Minor())
		return result.Changelog{
			Title: fmt.Sprintf("%d.%d", v.Major(), v.Minor()),
			Body: fmt.Sprintf(`Golang changelog for version "%d.%d" is available on %q`,
				v.Major(),
				v.Minor(),
				redact.URL(url)),
			URL: url,
		}
	}

	url := fmt.Sprintf("https://go.dev/doc/devel/release#go%d.%d.minor", v.Major(), v.Minor())
	return result.Changelog{
		Title: v.String(),
		Body:  fmt.Sprintf("Golang changelog for version %q is available on %q", v.String(), redact.URL(url)),
		URL:   url,
	}
}
