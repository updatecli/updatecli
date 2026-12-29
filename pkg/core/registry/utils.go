package registry

import (
	"context"
	"fmt"
	"sort"

	"github.com/Masterminds/semver/v3"
	"github.com/updatecli/updatecli/pkg/core/log"
	"oras.land/oras-go/v2/registry"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/credentials"
	"oras.land/oras-go/v2/registry/remote/retry"
)

// getLatestTagSortedBySemver returns the latest tag sorted by semver
func getLatestTagSortedBySemver(refName string, disableTLS bool) (string, error) {

	repo, err := remote.NewRepository(refName)
	if err != nil {
		return "", fmt.Errorf("query repository: %w", err)
	}

	if disableTLS {
		repo.PlainHTTP = true
	}

	if err := getCredentialsFromDockerStore(repo); err != nil {
		return "", fmt.Errorf("credstore from docker: %w", err)
	}

	ctx := context.Background()
	ctx = auth.AppendRepositoryScope(ctx, repo.Reference, auth.ActionPull, auth.ActionPush)

	tags, err := registry.Tags(ctx, repo)

	if err != nil {
		return "", fmt.Errorf("get tags: %w", err)
	}

	result := []*semver.Version{}
	for i := range tags {
		s, err := semver.NewVersion(tags[i])
		if err != nil {
			log.Debugf("Ignoring tag %q - %q", tags[i], err)
			continue
		}

		result = append(result, s)
	}

	if len(result) == 0 {
		return "", fmt.Errorf("no valid semver tags found")
	}

	sort.Sort(semver.Collection(result))
	sort.Sort(sort.Reverse(semver.Collection(result)))

	latestTag := result[0].Original()
	log.Debugf("latest tag identified %q", latestTag)

	return latestTag, nil
}

// getCredentialsFromDockerStore get the credentials from the docker credential store
func getCredentialsFromDockerStore(repo *remote.Repository) error {

	storeOpts := credentials.StoreOptions{
		DetectDefaultNativeStore: true,
	}
	credStore, err := credentials.NewStoreFromDocker(storeOpts)
	if err != nil {
		return fmt.Errorf("credstore from docker: %w", err)
	}

	repo.Client = &auth.Client{
		Client:     retry.DefaultClient,
		Cache:      auth.NewSingleContextCache(),
		Credential: credentials.Credential(credStore),
	}

	return nil
}
