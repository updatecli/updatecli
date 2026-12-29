package npm

import (
	"context"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/result"

	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
)

// Changelog returns the link to the found npm package version's deprecated info
func (n Npm) Changelog(from, to string) *result.Changelogs {

	_, _, err := n.getVersions(context.Background())
	if err != nil {
		return nil
	}

	if len(n.data.Versions) == 0 {
		return nil
	}

	if n.data.Repository.Type == "git" && n.data.Repository.URL != "" {
		if releases := forge.Search(n.data.Repository.URL, from, to); releases != nil {
			return releases
		}
	}

	return GetChangelogFromNPMRegistry(&n.data, from, to)

}

// filterVersions filters versions based on from and to
func filterVersions(versions []string, from, to string) []string {

	if from == "" && to == "" {
		return versions
	}

	foundFrom := false

	filteredVersions := []string{}

	for _, version := range versions {
		if to != "" && version == to {
			filteredVersions = append(filteredVersions, version)
			break
		}

		if from != "" && version == from {
			foundFrom = true
			continue
		}

		if foundFrom {
			filteredVersions = append(filteredVersions, version)
		}
	}

	if len(filteredVersions) == 0 {
		return nil
	}

	return filteredVersions
}

func GetChangelogFromNPMRegistry(data *Data, from, to string) *result.Changelogs {
	var changelogs result.Changelogs

	for _, i := range filterVersions(data.orderedVersions, from, to) {
		version, found := data.Versions[i]
		if !found {
			continue
		}
		changelog := result.Changelog{
			Title: version.Version,
		}

		if deprecatedMessage, ok := version.Deprecated.(string); ok {
			changelog.Body = fmt.Sprintf("Deprecated warning: %s", deprecatedMessage)
		}

		changelogs = append(changelogs, changelog)
	}

	if len(changelogs) == 0 {
		return nil
	}

	return &changelogs
}
