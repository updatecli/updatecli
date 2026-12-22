package registry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/name"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/updatecli/updatecli/pkg/core/log"
	oras "oras.land/oras-go/v2"
	"oras.land/oras-go/v2/content/file"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
)

// PushData is the data structure for the Push function.
type PushData struct {
	PolicyMetadataFile   string
	ManifestsFiles       []string
	ValuesFiles          []string
	SecretsFiles         []string
	AssetsFiles          []string
	PolicyReferenceNames []string
	DisableTLS           bool
	FileStore            string
	Overwrite            bool
}

// Push pushes updatecli manifest(s) as an OCI image to an OCI registry.
func Push(p PushData) error {
	var err error

	policySpec, err := LoadPolicyFile(p.PolicyMetadataFile)
	if err != nil {
		return fmt.Errorf("load policy file: %w", err)
	}

	log.Infof("Pushing Updatecli policy:\n\t=> %s\n\n", strings.Join(p.PolicyReferenceNames, "\n\t=> "))

	if p.FileStore == "" {
		p.FileStore, err = os.Getwd()
		if err != nil {
			log.Errorln(err)
		}
	}

	// Create a file store
	fs, err := file.New(p.FileStore)
	if err != nil {
		return fmt.Errorf("create file store: %w", err)
	}

	defer fs.Close()

	// Leave the file times out of the directory tarballs, so publishing the same policy
	// again gives the same digest, along with the "created" annotation.
	fs.TarReproducible = true
	ctx := context.Background()

	// Add files to the file store
	fileDescriptors := make([]v1.Descriptor, 0, len(p.ManifestsFiles))

	addfiles := func(files []string, mediaType string) error {
		for i := range files {
			fileDescriptor, err := fs.Add(ctx, files[i], mediaType, "")
			if err != nil {
				return fmt.Errorf("add file %s: %v", files[i], err)
			}

			fileDescriptors = append(fileDescriptors, fileDescriptor)
		}
		return nil
	}

	if err = addfiles(p.ManifestsFiles, updatecliManifestMediaType); err != nil {
		return fmt.Errorf("add manifests: %w", err)
	}

	if err = addfiles(p.ValuesFiles, updatecliValueMediaType); err != nil {
		return fmt.Errorf("add values: %w", err)
	}

	if err = addfiles(p.SecretsFiles, updatecliSecretMediaType); err != nil {
		return fmt.Errorf("add secrets: %w", err)
	}

	if err = addfiles(p.AssetsFiles, updatecliAssetMediaType); err != nil {
		return fmt.Errorf("add assets: %w", err)
	}

	// 2. Pack the files and tag the packed manifest
	opts := oras.PackManifestOptions{
		Layers: fileDescriptors,
	}

	created, err := createdTime()
	if err != nil {
		return err
	}

	opts.ManifestAnnotations = policyAnnotations(policySpec, created)

	manifestDescriptor, err := oras.PackManifest(ctx, fs, oras.PackManifestVersion1_1, PolicyArtifactType, opts)
	if err != nil {
		return fmt.Errorf("pack manifest: %w", err)
	}

	for i := range p.PolicyReferenceNames {

		refName, err := name.ParseReference(p.PolicyReferenceNames[i])
		if err != nil {
			log.Errorf("parse reference: %s", err)
			continue
		}

		tag := policySpec.Version

		if err = fs.Tag(ctx, manifestDescriptor, tag); err != nil {
			return fmt.Errorf("tag manifest: %w", err)
		}

		// 3. Connect to a remote repository
		repo, err := remote.NewRepository(refName.Name())
		if err != nil {
			return fmt.Errorf("connect to remote repository: %w", err)
		}
		ctx = auth.AppendRepositoryScope(ctx, repo.Reference, auth.ActionPush, auth.ActionPull)

		if p.DisableTLS {
			repo.PlainHTTP = true
		}

		// 2. Get credentials from the docker credential store
		if err := getCredentialsFromDockerStore(repo); err != nil {
			return fmt.Errorf("credstore from docker: %w", err)
		}

		_, _, err = repo.FetchReference(ctx, tag)
		if err == nil && !p.Overwrite {
			log.Infof("tag %q already published for policy %s", tag, p.PolicyReferenceNames[i])
			return nil
		} else if err == nil {
			log.Infof("overwriting, already published, tag %q for policy %s", tag, p.PolicyReferenceNames[i])

		} else if errors.Is(err, errdef.ErrNotFound) {
			log.Infof("publishing policy %s", tag)
		} else {
			return fmt.Errorf("check if %s is already published: %s", p.PolicyReferenceNames[i], err)
		}

		// 3. Copy from the file store to the remote repository
		_, err = oras.Copy(ctx, fs, tag, repo, tag, oras.DefaultCopyOptions)
		if err != nil {
			return fmt.Errorf("upload artifact to %s: %w", repo.Reference.Reference, err)
		}
	}

	return nil
}

// policyAnnotations returns the manifest annotations of a policy, leaving out the empty ones.
func policyAnnotations(policySpec *PolicySpec, created time.Time) map[string]string {
	// Keys from the OCI pre-defined annotations, understood by OCI registries
	// https://github.com/opencontainers/image-spec/blob/main/annotations.md
	// The changelog has no OCI key, so it uses the Updatecli namespace.
	annotations := map[string]string{
		"org.opencontainers.image.created":       created.Format(time.RFC3339),
		"org.opencontainers.image.authors":       strings.Join(policySpec.Authors, ", "),
		"org.opencontainers.image.url":           policySpec.URL,
		"org.opencontainers.image.documentation": policySpec.Documentation,
		"org.opencontainers.image.source":        policySpec.Source,
		"org.opencontainers.image.version":       policySpec.Version,
		"org.opencontainers.image.vendor":        policySpec.Vendor,
		"org.opencontainers.image.licenses":      licenseExpression(policySpec.Licenses),
		// No "org.opencontainers.image.title": oras copies the manifest annotations to the
		// manifest descriptor, and its file store writes any descriptor with a title to a
		// file of that name.
		"org.opencontainers.image.description": policySpec.Description,
		PolicyChangelogAnnotation:              policySpec.Changelog,
	}

	for key, value := range annotations {
		if value == "" {
			delete(annotations, key)
		}
	}

	return annotations
}

// createdTime returns the creation time of a policy: SOURCE_DATE_EPOCH when set, so
// publishing the same policy twice gives the same digest, or else the current time.
// https://reproducible-builds.org/docs/source-date-epoch/
func createdTime() (time.Time, error) {
	epoch, ok := os.LookupEnv(sourceDateEpochEnv)
	if !ok || epoch == "" {
		return time.Now().UTC(), nil
	}

	seconds, err := strconv.ParseInt(epoch, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid %s %q: %w", sourceDateEpochEnv, epoch, err)
	}

	return time.Unix(seconds, 0).UTC(), nil
}

// licenseExpression returns the SPDX expression of the policy licenses, which must all apply.
// An entry holding an "OR" is put in parentheses, since "AND" takes precedence over "OR".
func licenseExpression(licenses []string) string {
	terms := make([]string, 0, len(licenses))
	for _, license := range licenses {
		license = strings.TrimSpace(license)
		switch {
		case license == "":
			continue
		case len(licenses) > 1 && strings.Contains(license, " OR "):
			license = "(" + license + ")"
		}
		terms = append(terms, license)
	}

	return strings.Join(terms, " AND ")
}
