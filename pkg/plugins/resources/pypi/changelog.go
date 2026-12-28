package pypi

import (
	"context"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/result"

	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
)

// Changelog returns release notes for the package between the from and to versions.
func (p *Pypi) Changelog(from, to string) *result.Changelogs {
	// Only the package metadata is needed, which the source already fetched in the same run.
	// Searching versions again would repeat the age filter, whose outcome must not prevent
	// the changelog.
	if p.data.Info.Name == "" && len(p.data.Releases) == 0 {
		data, err := p.getPackageData(context.Background())
		if err != nil {
			return nil
		}
		p.data = data
	}

	// Prefer forge releases when a Source URL is provided in project_urls.
	if sourceURL, ok := p.data.Info.ProjectURLs["Source"]; ok {
		if releases := forge.Search(sourceURL, from, to); releases != nil {
			return releases
		}
	}

	return changelogFromPyPI(p.spec.Name, p.spec.URL, from, to)
}

// changelogFromPyPI builds fallback changelog entries pointing to PyPI release pages.
func changelogFromPyPI(packageName, baseURL, from, to string) *result.Changelogs {
	var changelogs result.Changelogs

	versions := []string{from}
	if to != from && to != "" {
		versions = append(versions, to)
	}

	for _, ver := range versions {
		if ver == "" {
			continue
		}
		changelogs = append(changelogs, result.Changelog{
			Title: ver,
			URL:   fmt.Sprintf("%spypi/%s/%s/", baseURL, packageName, ver),
		})
	}

	if len(changelogs) == 0 {
		return nil
	}

	return &changelogs
}
