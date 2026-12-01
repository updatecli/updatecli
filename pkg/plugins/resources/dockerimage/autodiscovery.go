package dockerimage

import (
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// ValidateAutodiscoveryAge checks the age filter of an autodiscovery crawler generating
// dockerimage sources, filter being the version filter set in the crawler spec.
func ValidateAutodiscoveryAge(ageFilter age.AutodiscoverySpec, filter version.Filter) error {
	if err := ageFilter.Validate(); err != nil {
		return fmt.Errorf("wrong age spec: %w", err)
	}

	// The generated sources would all fail, see checkAgeFilter
	if !ageFilter.Spec.IsZero() && filter.Kind == version.LATESTVERSIONKIND {
		return errors.New(`age can't be combined with the versionfilter kind "latest", as the registry lists tags alphabetically, not by date`)
	}

	return nil
}
