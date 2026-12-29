package helm

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/resources/dockerimage"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

type imageRef struct {
	Registry   string
	Repository string
	Tag        string
}

type valuesContent struct {
	Image  imageRef
	Images map[string]imageRef
}

//nolint:funlen
func (h Helm) discoverHelmContainerManifests() ([][]byte, error) {

	var manifests [][]byte

	searchFromDir := h.rootDir
	// If the spec.RootDir is an absolute path, then it as already been set
	// correctly in the New function.
	if h.spec.RootDir != "" && !path.IsAbs(h.spec.RootDir) {
		searchFromDir = filepath.Join(h.rootDir, h.spec.RootDir)
	}

	foundValuesFiles, err := searchChartFiles(
		searchFromDir,
		[]string{"values.yaml", "values.yml"})

	if err != nil {
		return nil, err
	}

	for _, foundValueFile := range foundValuesFiles {

		log.Debugf("parsing file %q", foundValueFile)

		relativeFoundValueFile, err := filepath.Rel(h.rootDir, foundValueFile)
		if err != nil {
			// Jump to the next Helm chart if current failed
			log.Errorln(err)
			continue
		}

		chartRelativeMetadataPath := filepath.Dir(relativeFoundValueFile)
		chartName := filepath.Base(chartRelativeMetadataPath)

		// Retrieve chart dependencies for each chart
		values, err := getValuesFileContent(foundValueFile)
		if err != nil {
			return nil, err
		}

		if values == nil {
			continue
		}

		type imageData struct {
			registry           string
			repository         string
			tag                string
			yamlRegistryPath   string
			yamlRepositoryPath string
			yamlTagPath        string
		}

		var images []imageData

		appendImages := func(registry, repository, tag, yamlRegistryPath, yamlRepositoryPath, yamlTagPath string) {
			// In case a digest is specified in the repository, we want to remove it
			if strings.Contains(repository, "@sha256") {
				repository = strings.Split(repository, "@")[0]
			}

			// In case a digest is specified in the tag, we want to remove it
			if strings.Contains(tag, "@sha256") {
				tagArray := strings.Split(tag, "@")
				if len(tagArray) > 1 {
					tag = tagArray[0]
				}
			}

			if tag == "" {
				log.Debugf("No tag set for image %q using 'latest' as default", repository)
				tag = "latest"
			}

			if repository == "" {
				return
			}

			images = append(images, imageData{
				registry:           registry,
				repository:         repository,
				tag:                tag,
				yamlRegistryPath:   yamlRegistryPath,
				yamlRepositoryPath: yamlRepositoryPath,
				yamlTagPath:        yamlTagPath,
			})
		}

		if values.Image.Repository != "" {
			appendImages(
				values.Image.Registry,
				values.Image.Repository,
				values.Image.Tag,
				"$.image.registry",
				"$.image.repository",
				"$.image.tag")
		}

		for id := range values.Images {

			if values.Images[id].Tag == "" || values.Images[id].Repository == "" {
				continue
			}

			appendImages(
				values.Images[id].Registry,
				values.Images[id].Repository,
				values.Images[id].Tag,
				fmt.Sprintf("$.images.%s.registry", id),
				fmt.Sprintf("$.images.%s.repository", id),
				fmt.Sprintf("$.images.%s.tag", id),
			)
		}

		for _, image := range images {

			// Compose the container source considering the registry and repository
			var imageName string
			if image.registry == "" {
				imageName = image.repository
			} else {
				imageName = strings.Join([]string{
					strings.Trim(image.registry, "/"),
					strings.Trim(image.repository, "/"),
				}, "/")
			}

			imageTag := image.tag

			imageSourceSlug := strings.ReplaceAll(imageName, "/", "_")

			// Test if the ignore rule based on path is respected
			if len(h.spec.Ignore) > 0 {
				if h.spec.Ignore.isMatchingRules(h.rootDir, chartRelativeMetadataPath, "", "", imageName, imageTag) {
					log.Debugf("Ignoring container version update from file %q, as matching ignore rule(s)\n", relativeFoundValueFile)
					continue
				}
			}

			// Test if the only rule based on path is respected
			if len(h.spec.Only) > 0 {
				if !h.spec.Only.isMatchingRules(h.rootDir, chartRelativeMetadataPath, "", "", imageName, imageTag) {
					log.Debugf("Ignoring container version update from %q, as not matching only rule(s)\n", relativeFoundValueFile)
					continue
				}
			}

			// New versions are looked up under the upstream name, while the target keeps
			// the image name written in the values file. When registry and repository
			// are separate keys, the mapping applies to the image name made of both.
			sourceImageName := h.spec.RegistryMappings.Resolve(imageName)

			// Try to be smart by detecting the best versionfilter
			sourceSpec := dockerimage.NewDockerImageSpecFromImage(sourceImageName, imageTag, h.spec.Auths)

			versionFilterKind := h.versionFilter.Kind
			versionFilterPattern := h.versionFilter.Pattern
			versionFilterRegex := h.versionFilter.Regex
			tagFilter := "*"
			var currentTagAge age.Spec

			registryUsername := ""
			registryPassword := ""
			registryToken := ""

			if sourceSpec != nil {
				versionFilterKind = sourceSpec.VersionFilter.Kind
				versionFilterPattern = sourceSpec.VersionFilter.Pattern
				versionFilterRegex = sourceSpec.VersionFilter.Regex
				tagFilter = sourceSpec.TagFilter

				registryPassword = sourceSpec.Password
				registryUsername = sourceSpec.Username
				registryToken = sourceSpec.Token
			}

			// If a versionfilter is specified in the manifest then we want to be sure that it takes precedence.
			// The tag filter derived from the current tag is kept, so that the image variant such as "alpine"
			// doesn't change: the autodiscovery spec has no tag filter to override it.
			if !h.spec.VersionFilter.IsZero() {
				versionFilterKind = h.versionFilter.Kind
				versionFilterPattern, currentTagAge = dockerimage.AutodiscoveryVersionPattern(h.spec.Age, h.versionFilter, image.tag, "*")
				versionFilterRegex = h.versionFilter.Regex
			} else if h.spec.Age.MayDowngrade() {
				versionFilterPattern = version.UnboundedPattern(image.tag)
			}

			// A mirror may not serve a version found upstream yet, or may serve it under
			// another digest, so the target only runs once the mirror has what it writes.
			mirrorCondition := sourceImageName != imageName
			mirrorConditionSourceID := "image"
			if h.digest {
				mirrorConditionSourceID = "image-digest"
			}
			mirrorCredential, _ := dockerimage.RegistryCredentials(imageName, h.spec.Auths)

			var tmpl *template.Template
			if h.digest && sourceSpec != nil {
				tmpl, err = template.New("manifest").Parse(age.ManifestTemplate + dockerimage.AutodiscoveryManifestTemplate + manifestTemplateDigestAndLatest)
				if err != nil {
					return nil, err
				}
			} else if h.digest && sourceSpec == nil {
				tmpl, err = template.New("manifest").Parse(age.ManifestTemplate + dockerimage.AutodiscoveryManifestTemplate + manifestTemplateDigest)
				if err != nil {
					return nil, err
				}
			} else if !h.digest && sourceSpec != nil {
				tmpl, err = template.New("manifest").Parse(age.ManifestTemplate + dockerimage.AutodiscoveryManifestTemplate + manifestTemplateLatest)
				if err != nil {
					return nil, err
				}
			} else {
				log.Infoln("No source spec detected")
				return nil, nil
			}

			params := struct {
				ActionID                    string
				ImageName                   string
				ImageTag                    string
				ChartName                   string
				HasRegistry                 bool
				ConditionRegistryID         string
				ConditionRegistryKey        string
				ConditionRegistryName       string
				ConditionRegistryValue      string
				ConditionRepositoryID       string
				ConditionRepositoryKey      string
				ConditionRepositoryName     string
				ConditionRepositoryValue    string
				SourceVersionFilterKind     string
				SourceVersionFilterPattern  string
				SourceAge                   age.Spec
				SourceVersionFilterRegex    string
				SourceImageName             string
				SourceTagFilter             string
				RegistryUsername            string
				RegistryPassword            string
				RegistryToken               string
				TargetID                    string
				TargetKey                   string
				TargetFile                  string
				TargetChartName             string
				TargetChartSkipPackaging    bool
				TargetChartVersionIncrement string
				File                        string
				ScmID                       string
				MirrorCondition             bool
				MirrorConditionSourceID     string
				MirrorUsername              string
				MirrorPassword              string
				MirrorToken                 string
				CurrentTagAge               dockerimage.CurrentTagAgeCondition
			}{
				ActionID:                    h.actionID,
				ImageName:                   imageName,
				ImageTag:                    imageTag,
				ChartName:                   chartName,
				HasRegistry:                 image.registry != "",
				ConditionRegistryID:         imageSourceSlug + "-registry",
				ConditionRegistryKey:        image.yamlRegistryPath,
				ConditionRegistryName:       fmt.Sprintf("Ensure container registry %q is specified", image.registry),
				ConditionRegistryValue:      image.registry,
				ConditionRepositoryID:       imageSourceSlug + "-repository",
				ConditionRepositoryKey:      image.yamlRepositoryPath,
				ConditionRepositoryName:     fmt.Sprintf("Ensure container repository %q is specified", image.repository),
				ConditionRepositoryValue:    image.repository,
				SourceVersionFilterKind:     versionFilterKind,
				SourceVersionFilterPattern:  versionFilterPattern,
				SourceAge:                   h.spec.Age.Spec,
				SourceVersionFilterRegex:    versionFilterRegex,
				SourceImageName:             sourceImageName,
				SourceTagFilter:             tagFilter,
				RegistryUsername:            registryUsername,
				RegistryPassword:            registryPassword,
				RegistryToken:               registryToken,
				TargetID:                    imageSourceSlug,
				TargetKey:                   image.yamlTagPath,
				TargetChartName:             chartRelativeMetadataPath,
				TargetChartSkipPackaging:    h.spec.SkipPackaging,
				TargetChartVersionIncrement: h.spec.VersionIncrement,
				TargetFile:                  filepath.Base(foundValueFile),
				File:                        relativeFoundValueFile,
				ScmID:                       h.scmID,
				MirrorCondition:             mirrorCondition,
				MirrorConditionSourceID:     mirrorConditionSourceID,
				MirrorUsername:              mirrorCredential.Username,
				MirrorPassword:              mirrorCredential.Password,
				MirrorToken:                 mirrorCredential.Token,
				CurrentTagAge:               dockerimage.NewCurrentTagAgeCondition(imageSourceSlug+"-currenttagage", sourceSpec, image.tag, currentTagAge),
			}

			manifest := bytes.Buffer{}
			if err := tmpl.Execute(&manifest, params); err != nil {
				return nil, err
			}

			manifests = append(manifests, manifest.Bytes())
		}
	}

	return manifests, nil
}
