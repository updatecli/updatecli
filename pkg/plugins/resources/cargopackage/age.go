package cargopackage

import (
	"errors"
	"time"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
)

var (
	// errNoReleaseDate is returned, with age.ErrNoVersionMatchingAge, when the registry doesn't
	// date the versions the age filter would have to check, so that waiting won't help.
	errNoReleaseDate = errors.New("the registry reports no release date")
)

// releaseDate returns the publication date of a version, from the "created_at" field
// returned by the crates.io API. It returns false when the registry doesn't report a valid one,
// such as a registry index, which holds no dates.
func releaseDate(v PackageVersion) (time.Time, bool) {
	if v.CreatedAt == "" {
		return time.Time{}, false
	}

	date, err := time.Parse(time.RFC3339, v.CreatedAt)
	if err != nil {
		log.Debugf("ignoring invalid release date %q of version %q: %s", v.CreatedAt, v.Num, err)
		return time.Time{}, false
	}

	return date, true
}

// filterVersionsByAge returns the versions published inside the age window, and the versions
// whose release date is known. A version without a release date is never kept, as the age
// filter can't be applied to it.
func filterVersionsByAge(versions []PackageVersion, releaseAge age.Spec) (kept, dated []string) {
	now := time.Now()

	for _, v := range versions {
		date, found := releaseDate(v)
		if !found {
			log.Debugf("ignoring version %q because the registry doesn't report any release date for it", v.Num)
			continue
		}

		dated = append(dated, v.Num)

		if releaseAge.IsOlderThan(date, &now) {
			log.Debugf("ignoring version %q because its age is below %q (released on %s)", v.Num, releaseAge.Minimum, date)
			continue
		}

		if releaseAge.IsNewerThan(date, &now) {
			log.Debugf("ignoring version %q because its age is above %q (released on %s)", v.Num, releaseAge.Maximum, date)
			continue
		}

		kept = append(kept, v.Num)
	}

	return kept, dated
}
