package flux

import (
	"io/fs"
	"path/filepath"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/fswalk"
)

// searchFluxFiles will look, recursively, for every files containing a flux helmrelease or helmrepository from a root directory.
func (f *Flux) searchFluxFiles(rootDir string, files []string) error {

	log.Debugf("Looking for Flux file(s) in %q", rootDir)

	if err := fswalk.WalkDir(rootDir, func(path string, d fs.DirEntry) error {
		for _, foundFile := range files {
			if !d.IsDir() {
				match, err := filepath.Match(foundFile, d.Name())
				if err != nil {
					continue
				}

				// if file doesn't match the pattern, skip it
				if !match {
					continue
				}

				ociRepository, err := loadOCIRepository(path)
				if err != nil {
					log.Debugf("Failed loading document from %s as OCI Repository: %s", path, err)
				}
				if len(ociRepository) > 0 {
					f.ociRepositoryFiles = append(f.ociRepositoryFiles, path)
				}

				helmRepository, err := loadHelmRepositoryData(path)
				if err != nil {
					log.Debugf("Failed loading document from %s as HelmRepository: %s", path, err)
				}
				if len(helmRepository) > 0 {
					f.helmRepositories = append(f.helmRepositories, helmRepository...)
				}

				helmRelease, err := loadHelmRelease(path)
				if err != nil {
					log.Debugf("Failed loading document from %s as HelmRelease: %s", path, err)
				}
				if len(helmRelease) > 0 {
					log.Debugf("Found %d HelmRelease object(s) in %s", len(helmRelease), path)
					f.helmReleaseFiles = append(f.helmReleaseFiles, path)
				}
			}
		}

		return nil
	}); err != nil {
		return err
	}

	if len(f.helmReleaseFiles) > 0 {
		log.Debugf("%d Flux file(s) found container helmRelease definition", len(f.helmReleaseFiles))
	}
	if len(f.ociRepositoryFiles) > 0 {
		log.Debugf("%d Flux file(s) found container ociRepository definition", len(f.ociRepositoryFiles))
	}
	if len(f.helmRepositories) > 0 {
		log.Debugf("%d Flux file(s) found container helmRepository definition", len(f.helmRepositories))
	}

	return nil
}
