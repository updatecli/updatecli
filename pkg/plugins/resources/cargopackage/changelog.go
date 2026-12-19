package cargopackage

import (
	"context"
	"net/url"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
	githubChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/github/v3"
)

// Changelog returns release notes from the repository listed on crates.io.
func (cp *CargoPackage) Changelog(from, to string) *result.Changelogs {
	if cp.isSCM || cp.registry.SCMID != "" || cp.registry.URL != cratesDefaultIndexApiUrl {
		return nil
	}

	data, err := cp.getPackageData(context.Background())
	if err != nil || data.Crate.Repository == "" {
		return nil
	}

	repo, err := url.Parse(data.Crate.Repository)
	if err != nil || !strings.EqualFold(repo.Hostname(), "github.com") {
		return giteaChangelog.SearchRepository(data.Crate.Repository, from, to)
	}

	parts := strings.SplitN(strings.Trim(repo.Path, "/"), "/", 3)
	if len(parts) < 2 {
		return nil
	}

	changelog := githubChangelog.Changelog{
		Owner:      parts[0],
		Repository: strings.TrimSuffix(parts[1], ".git"),
	}
	if changelog.Repository == "" {
		return nil
	}

	releases, err := changelog.Search(from, to)
	if err != nil {
		log.Debugf("searching GitHub releases for %s/%s: %s", changelog.Owner, changelog.Repository, err)
		return nil
	}
	if len(releases) == 0 {
		return nil
	}
	return &releases
}
