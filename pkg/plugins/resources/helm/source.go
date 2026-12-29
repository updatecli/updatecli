package helm

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
	"helm.sh/helm/v3/pkg/repo"
)

// Source return the latest version
func (c *Chart) Source(ctx context.Context, pathResolver pathresolver.Resolver, resultSource *result.Source) error {

	if strings.HasPrefix(c.spec.URL, "oci://") {
		return c.OCISource(resultSource)
	}

	var index repo.IndexFile
	var err error

	if strings.HasPrefix(c.spec.URL, "https://") || strings.HasPrefix(c.spec.URL, "http://") {
		index, err = c.GetRepoIndexFromURL(ctx)
		if err != nil {
			return fmt.Errorf("getting repo index from url: %w", err)
		}
	} else {
		index, err = c.GetRepoIndexFromFile(pathResolver)
		if err != nil {
			return fmt.Errorf("getting repo index from file: %w", err)
		}
	}

	entriesVersion, found := index.Entries[c.spec.Name]
	if !found {
		return fmt.Errorf("helm chart %q not found from Helm Chart repository %q", c.spec.Name, c.spec.URL)
	}

	// published holds every chart version, dated the ones with a "created" date in the
	// index and versions the ones within the age window
	var published, dated, versions []string
	for i := len(entriesVersion) - 1; i >= 0; i-- {
		entry := entriesVersion[i]
		published = append(published, entry.Version)
		if c.spec.Age.IsZero() {
			versions = append(versions, entry.Version)
			continue
		}
		if entry.Created.IsZero() {
			log.Debugf("ignoring chart version %q, as the repository index reports no creation date", entry.Version)
			continue
		}
		dated = append(dated, entry.Version)
		if !c.spec.Age.Matches(entry.Created) {
			log.Debugf("ignoring chart version %q, created on %s, as outside of the age window", entry.Version, entry.Created)
			continue
		}
		versions = append(versions, entry.Version)
	}

	c.foundVersion, err = age.Search(&c.versionFilter, dated, versions)
	if err != nil {
		/*
			Every chart version matching the version filter may still be cooling down, or,
			while no version passes the age filter, lack the creation date the age filter
			needs. Both report an age hold, so the source is skipped rather than failed.
		*/
		if errors.Is(err, age.ErrNoVersionMatchingAge) ||
			(!c.spec.Age.IsZero() && len(versions) == 0 && age.MatchesUndated(&c.versionFilter, published, dated)) {
			log.Debugf("%s", err)
			resultSource.Result = result.SKIPPED
			resultSource.Description = fmt.Sprintf("no version of the Helm Chart %q matching the version filter matches the age filter yet", c.spec.Name)
			return nil
		}
		return fmt.Errorf("filtering version: %w", err)
	}

	resultSource.Information = c.foundVersion.GetVersion()
	if resultSource.Information == "" {
		return fmt.Errorf("no Helm Chart version found for %q", c.spec.Name)
	}

	resultSource.Result = result.SUCCESS
	resultSource.Description = fmt.Sprintf("Helm Chart %q version %q is found from repository %q",
		c.spec.Name,
		resultSource.Information,
		c.spec.URL)

	return nil
}
