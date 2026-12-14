package ko

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"text/template"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/resources/dockerimage"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

var (
	// DefaultKoFiles specifies accepted Kubernetes files
	DefaultKoFiles []string = []string{".ko.yaml"}
)

func (k Ko) discoverContainerManifests() ([][]byte, error) {

	var manifests [][]byte

	searchFromDir := k.rootDir
	// If the spec.RootDir is an absolute path, then it as already been set
	// correctly in the New function.
	if k.spec.RootDir != "" && !path.IsAbs(k.spec.RootDir) {
		searchFromDir = filepath.Join(k.rootDir, k.spec.RootDir)
	}

	koFiles, err := searchKosFiles(
		searchFromDir,
		DefaultKoFiles)
	if err != nil {
		return nil, err
	}

	for _, koFile := range koFiles {
		log.Debugf("parsing file %q", koFile)

		relativeFoundKoFile, err := filepath.Rel(k.rootDir, koFile)
		if err != nil {
			// Let's try the next chart if one fail
			log.Debugln(err)
			continue
		}

		data, err := getKoManifestData(koFile)
		if err != nil {
			log.Debugln(err)
			continue
		}

		if data == nil {
			continue
		}

		for i, image := range data.BaseImageOverrides {

			manifest, err := k.generateContainerManifest(
				fmt.Sprintf(`$.baseImageOverrides.'%s'`, i),
				image,
				relativeFoundKoFile)
			if err != nil {
				log.Debugln(err)
				continue
			}

			if manifest == nil {
				continue
			}

			manifests = append(manifests, manifest)
		}

		if data.DefaultBaseImage != "" {

			manifest, err := k.generateContainerManifest("$.defaultBaseImage", data.DefaultBaseImage, relativeFoundKoFile)
			if err != nil {
				log.Debugln(err)
				continue
			}

			if manifest == nil {
				continue
			}

			manifests = append(manifests, manifest)
		}

	}

	return manifests, nil
}

func (k Ko) generateContainerManifest(targetKey, image, relativeFoundKoFile string) ([]byte, error) {
	var err error

	if image == "" {
		return nil, nil
	}

	imageName, imageTag, imageDigest, err := dockerimage.ParseOCIReferenceInfo(image)
	if err != nil {
		return nil, fmt.Errorf("parsing image %q: %s", image, err)
	}

	if imageDigest != "" && imageTag == "" {
		return nil, fmt.Errorf("ignoring image %q because it has a digest but we can't identify the tag", image)
	}

	if len(k.spec.Ignore) > 0 {
		if k.spec.Ignore.isMatchingRules(k.rootDir, relativeFoundKoFile, imageName) {
			log.Debugf("Ignoring container %q from %q, as matching ignore rule(s)\n", imageName, relativeFoundKoFile)
			return nil, nil
		}
	}

	if len(k.spec.Only) > 0 {
		if !k.spec.Only.isMatchingRules(k.rootDir, relativeFoundKoFile, imageName) {
			log.Debugf("Ignoring container %q from %q, as not matching only rule(s)\n", imageName, relativeFoundKoFile)
			return nil, nil
		}
	}

	// New versions are looked up under the upstream name, while the target keeps
	// the image name written in the file.
	sourceImageName := k.spec.RegistryMappings.Resolve(imageName)

	sourceSpec := dockerimage.NewDockerImageSpecFromImage(sourceImageName, imageTag, k.spec.Auths)
	if sourceSpec == nil && !k.digest {
		log.Infoln("No source spec detected")
		return nil, nil
	}

	versionFilterKind := k.versionFilter.Kind
	versionFilterPattern := k.versionFilter.Pattern
	versionFilterRegex := k.versionFilter.Regex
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

		registryUsername = sourceSpec.Username
		registryPassword = sourceSpec.Password
		registryToken = sourceSpec.Token
	}

	// If a versionfilter is specified in the manifest then we want to be sure that it takes precedence
	if !k.spec.VersionFilter.IsZero() {
		versionFilterKind = k.versionFilter.Kind
		versionFilterPattern, currentTagAge = dockerimage.AutodiscoveryVersionPattern(k.spec.Age, k.versionFilter, imageTag, "*")
		versionFilterRegex = k.versionFilter.Regex
	} else if k.spec.Age.MayDowngrade() {
		versionFilterPattern = version.UnboundedPattern(imageTag)
	}

	// A mirror may not serve a version found upstream yet, or may serve it under
	// another digest, so the target only runs once the mirror has what it writes.
	sourceId := imageName
	mirrorCondition := sourceImageName != imageName
	mirrorConditionSourceID := sourceId
	if k.digest {
		mirrorConditionSourceID = sourceId + "-digest"
	}
	mirrorCredential, _ := dockerimage.RegistryCredentials(imageName, k.spec.Auths)

	var tmpl *template.Template
	if k.digest && sourceSpec != nil {
		tmpl, err = template.New("manifest").Parse(age.ManifestTemplate + dockerimage.AutodiscoveryManifestTemplate + manifestTemplateDigestAndLatest)
		if err != nil {
			return nil, err
		}
	} else if k.digest && sourceSpec == nil {
		tmpl, err = template.New("manifest").Parse(age.ManifestTemplate + dockerimage.AutodiscoveryManifestTemplate + manifestTemplateDigest)
		if err != nil {
			return nil, err
		}
	} else if !k.digest && sourceSpec != nil {
		tmpl, err = template.New("manifest").Parse(age.ManifestTemplate + dockerimage.AutodiscoveryManifestTemplate + manifestTemplateLatest)
		if err != nil {
			return nil, err
		}
	} else {
		log.Infoln("No source spec detected")
		return nil, nil
	}

	params := struct {
		ActionID                string
		ManifestName            string
		ImageName               string
		SourceImageName         string
		ImageTag                string
		SourceID                string
		SourceName              string
		SourceKind              string
		SourceTagFilter         string
		VersionFilterKind       string
		VersionFilterPattern    string
		SourceAge               age.Spec
		VersionFilterRegex      string
		RegistryUsername        string
		RegistryPassword        string
		RegistryToken           string
		TargetID                string
		TargetKey               string
		TargetPrefix            string
		TargetFile              string
		TargetName              string
		ScmID                   string
		MirrorCondition         bool
		MirrorConditionSourceID string
		MirrorUsername          string
		MirrorPassword          string
		MirrorToken             string
		CurrentTagAge           dockerimage.CurrentTagAgeCondition
	}{
		ActionID:         k.actionID,
		ManifestName:     fmt.Sprintf("deps: bump container image %q", imageName),
		ImageName:        imageName,
		SourceImageName:  sourceImageName,
		ImageTag:         imageTag,
		SourceID:         sourceId,
		SourceName:       fmt.Sprintf("get latest container image tag for %q", sourceImageName),
		SourceKind:       "dockerimage",
		SourceTagFilter:  tagFilter,
		TargetID:         imageName,
		TargetPrefix:     imageName + ":",
		TargetKey:        targetKey,
		TargetFile:       relativeFoundKoFile,
		TargetName:       fmt.Sprintf("deps: bump container image %q to {{ source %q }}", imageName, sourceId),
		RegistryUsername: registryUsername,
		RegistryPassword: registryPassword,
		RegistryToken:    registryToken,

		VersionFilterKind:    versionFilterKind,
		VersionFilterPattern: versionFilterPattern,
		SourceAge:            k.spec.Age.Spec,
		VersionFilterRegex:   versionFilterRegex,
		ScmID:                k.scmID,

		MirrorCondition:         mirrorCondition,
		MirrorConditionSourceID: mirrorConditionSourceID,
		MirrorUsername:          mirrorCredential.Username,
		MirrorPassword:          mirrorCredential.Password,
		MirrorToken:             mirrorCredential.Token,
		CurrentTagAge:           dockerimage.NewCurrentTagAgeCondition(sourceId+"-currenttagage", sourceSpec, imageTag, currentTagAge),
	}

	manifest := bytes.Buffer{}
	if err := tmpl.Execute(&manifest, params); err != nil {
		return nil, err
	}

	return manifest.Bytes(), nil
}
