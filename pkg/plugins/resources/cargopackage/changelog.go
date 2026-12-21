package cargopackage

import (
	"context"
	"time"

	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
)

// changelogTimeout bounds the crates.io request made to find the crate repository.
const changelogTimeout = 30 * time.Second

// Changelog returns release notes from the repository listed on crates.io.
func (cp *CargoPackage) Changelog(from, to string) *result.Changelogs {
	// A private registry's repository field may point anywhere, so only
	// crates.io metadata is trusted for the lookup.
	if cp.isSCM || cp.registry.SCMID != "" || cp.registry.URL != cratesDefaultIndexApiUrl {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), changelogTimeout)
	defer cancel()

	data, err := cp.getPackageData(ctx)
	if err != nil || data.Crate.Repository == "" {
		return nil
	}

	return forge.Search(data.Crate.Repository, from, to)
}
