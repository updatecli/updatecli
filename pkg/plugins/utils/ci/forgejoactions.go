package ci

import (
	"cmp"
	"fmt"
	"os"
	"strings"
)

// ForgejoActions detects Forgejo Actions.
type ForgejoActions struct{}

func (fa ForgejoActions) Name() string {
	return "Forgejo Actions workflow link"
}

// URL uses by_index=1 because Forgejo Runner can also run jobs on Gitea.
func (fa ForgejoActions) URL() string {
	// Workflows may override GITHUB_SERVER_URL with the public URL of the instance.
	serverURL := cmp.Or(os.Getenv("GITHUB_SERVER_URL"), os.Getenv("FORGEJO_SERVER_URL"))
	repository := cmp.Or(os.Getenv("FORGEJO_REPOSITORY"), os.Getenv("GITHUB_REPOSITORY"))
	runNumber := cmp.Or(os.Getenv("FORGEJO_RUN_NUMBER"), os.Getenv("GITHUB_RUN_NUMBER"))
	return fmt.Sprintf("%s/%s/actions/runs/%s?by_index=1", strings.TrimSuffix(serverURL, "/"), repository, runNumber)
}

func (fa ForgejoActions) IsDebug() bool {
	return GitHubActions{}.IsDebug()
}
