package precommit

import (
	"io/fs"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/fswalk"
)

const (
	PrecommitConfigFile string = ".pre-commit-config.yaml"
	gittagIdentifier    string = "gittag"
)

// searchPrecommitConfigFiles looks, recursively, for every files named .pre-commit-config.yaml from a root directory.
func searchPrecommitConfigFiles(rootDir string) ([]string, error) {
	foundFiles := []string{}

	log.Debugf("Looking for Precommit configuration modules in %q", rootDir)

	err := fswalk.WalkDir(rootDir, func(path string, d fs.DirEntry) error {
		fileName := d.Name()

		if fileName == PrecommitConfigFile {
			foundFiles = append(foundFiles, path)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return foundFiles, nil
}
