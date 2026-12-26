package bazelregistry

import (
	"context"
	"regexp"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/vprefix"
)

const (
	// maxRepositories bounds how many repositories of a module are searched for
	// release notes.
	maxRepositories = 10
)

var (
	// registryRevision matches the suffix of a version that only changes the
	// files of the registry, such as "1.2.3.bcr.1" for the release "1.2.3".
	registryRevision = regexp.MustCompile(`[.-]bcr.*$`)

	// searchForge retrieves the release notes between two versions of a
	// repository on a known forge. It is a variable so the tests can stub the
	// forge APIs.
	searchForge = forge.Search
)

// Changelog returns the release notes after "from" up to "to", read from the
// first repository of the module's metadata.json file that has them. It returns
// nil when both versions are revisions of the same release.
func (b *Bazelregistry) Changelog(from, to string) *result.Changelogs {
	fromRelease := registryRevision.ReplaceAllString(from, "")
	toRelease := registryRevision.ReplaceAllString(to, "")
	if vprefix.Equal(fromRelease, toRelease) && !vprefix.Equal(from, to) {
		return nil
	}

	// The HTTP client already bounds the request.
	metadata, err := b.fetchModuleMetadata(context.Background(), b.spec.Module)
	if err != nil {
		return nil
	}

	for _, repository := range metadata.Repository[:min(len(metadata.Repository), maxRepositories)] {
		if path, ok := strings.CutPrefix(repository, "github:"); ok {
			repository = "https://github.com/" + path
		}
		if releases := searchForge(repository, fromRelease, toRelease); releases != nil {
			return releases
		}
	}

	return nil
}
