package helmfile

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/fswalk"

	goyaml "go.yaml.in/yaml/v4"
)

// searchHelmfileFiles search, recursively, for every Helmfile files starting from a root directory.
func searchHelmfileFiles(rootDir string, files []string) ([]string, error) {
	helmfiles := []string{}

	log.Debugf("Looking for Helmfile(s) in %q", rootDir)

	err := fswalk.WalkDir(rootDir, func(path string, d fs.DirEntry) error {
		for _, f := range files {
			match, err := filepath.Match(f, d.Name())
			if err != nil {
				log.Errorln(err)
				continue
			}
			if match {
				helmfiles = append(helmfiles, path)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	log.Debugf("%d potential helmfile(s) found", len(helmfiles))

	return helmfiles, nil
}

// getHelmfileMetadata loads file content from a Helmfile file.
func getHelmfileMetadata(filename string) (*helmfileMetadata, error) {
	var helmfile helmfileMetadata

	if _, err := os.Stat(filename); err != nil {
		return nil, err
	}

	v, err := os.Open(filename)
	if err != nil {
		return nil, err
	}

	defer v.Close()

	content, err := io.ReadAll(v)
	if err != nil {
		return nil, err
	}

	err = goyaml.Unmarshal(content, &helmfile)
	if err != nil {
		return nil, err
	}

	if len(helmfile.Releases) == 0 {
		return nil, nil
	}

	for _, value := range helmfile.Releases {
		log.Debugf("Name: %q\n", value.Name)
		log.Debugf("Version: %q\n", value.Version)
	}

	return &helmfile, nil
}
