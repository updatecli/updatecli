package release

import (
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/client"
)

// Purl returns the package URL of the GitLab repository, so a release, a tag and a
// git tag of the same repository report the same identity.
// An empty "url" means gitlab.com, like the GitLab client does.
func (g *Gitlab) Purl() (string, error) {
	return purl.FromRepo(
		client.InstanceURL(client.EnsureValidURL(strings.TrimSpace(g.spec.URL))),
		client.GITLABDOMAIN,
		g.spec.Owner,
		g.spec.Repository,
	)
}
