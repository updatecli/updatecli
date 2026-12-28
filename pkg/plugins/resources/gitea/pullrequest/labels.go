package pullrequest

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	giteasdk "gitea.dev/sdk"
	"github.com/updatecli/updatecli/pkg/core/log"
)

// pullRequestLabels resolves names against the repository first, then the organization.
func (g *Gitea) pullRequestLabels(ctx context.Context, current []*giteasdk.Label) ([]*giteasdk.Label, error) {
	if len(g.spec.Labels) == 0 {
		return nil, nil
	}

	wanted := make(map[string]*giteasdk.Label)
	for _, name := range g.spec.Labels {
		wanted[name] = nil
	}
	var labels []*giteasdk.Label
	for _, org := range []bool{false, true} {
		if err := g.findLabels(ctx, wanted, org); err != nil {
			return nil, fmt.Errorf("looking up Gitea labels for %q: %w", g.FullRepoName, err)
		}
		for _, name := range g.spec.Labels {
			if label := wanted[name]; label != nil && !label.IsArchived {
				labels = append(labels, label)
				delete(wanted, name)
			}
		}
		if len(wanted) == 0 {
			break
		}
	}
	if err := checkExclusiveLabels(labels, current); err != nil {
		return nil, err
	}
	if len(wanted) == 0 || (g.spec.ForceLabelCreation != nil && !*g.spec.ForceLabelCreation) {
		return labels, nil
	}

	for _, name := range g.spec.Labels {
		// An archived label may still have an active organization match.
		// If neither is active, don't create a duplicate.
		if label, ok := wanted[name]; !ok || label != nil {
			continue
		}
		delete(wanted, name)
		label, _, err := g.client.Repositories.CreateLabel(ctx, g.Owner, g.Repository, giteasdk.CreateLabelOption{
			Name:        name,
			Color:       "#ededed",
			Description: "Created by Updatecli",
		})
		if err != nil {
			log.Warningf("Skipping label %q, unable to create it on repository %s: %s", name, g.FullRepoName, err)
			continue
		}
		log.Infof("Label %q created on repository %s", name, g.FullRepoName)
		labels = append(labels, label)
	}
	return labels, nil
}

func (g *Gitea) findLabels(ctx context.Context, wanted map[string]*giteasdk.Label, org bool) error {
	opts := giteasdk.ListOptions{Page: 1, PageSize: 50}
	seen := make(map[int64]bool)
	var total int
	for {
		var labels []*giteasdk.Label
		var resp *giteasdk.Response
		var err error
		if org {
			labels, resp, err = g.client.Organizations.ListOrgLabels(ctx, g.Owner, giteasdk.ListOrgLabelsOptions{ListOptions: opts})
			if err != nil {
				// A private organization can also return 404 to a repository collaborator.
				if opts.Page == 1 && resp != nil &&
					(resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden) && g.isUserRepository(ctx) {
					return nil
				}
				return fmt.Errorf("listing organization labels for %q: %w", g.Owner, err)
			}
		} else {
			labels, resp, err = g.client.Repositories.ListRepoLabels(ctx, g.Owner, g.Repository, giteasdk.ListLabelsOptions{ListOptions: opts})
			if err != nil {
				return err
			}
		}
		// The labels endpoints return X-Total-Count without a Link header.
		// A change between pages can hide a label we'd otherwise create again.
		count, err := strconv.Atoi(resp.Header.Get("X-Total-Count"))
		if err != nil || count < 0 {
			return fmt.Errorf("invalid X-Total-Count header %q", resp.Header.Get("X-Total-Count"))
		}
		if opts.Page == 1 {
			total = count
		}
		if count != total || len(seen)+len(labels) > total {
			return fmt.Errorf("Gitea labels changed while listing them")
		}
		for _, label := range labels {
			if seen[label.ID] {
				return fmt.Errorf("Gitea labels changed while listing them: repeated ID %d", label.ID)
			}
			seen[label.ID] = true
			other, ok := wanted[label.Name]
			if !ok {
				continue
			}
			if other == nil || other.IsArchived {
				wanted[label.Name] = label
			} else if !label.IsArchived && other.ID != label.ID {
				return fmt.Errorf("more than one label named %q", label.Name)
			}
		}

		if len(seen) == total {
			return nil
		}
		if len(labels) == 0 {
			return fmt.Errorf("expected %d labels, got %d", total, len(seen))
		}
		opts.Page++
	}
}

// The SDK doesn't expose the owner's type. Both Gitea and Forgejo explicitly
// reject listing teams on a user-owned repository.
func (g *Gitea) isUserRepository(ctx context.Context) bool {
	_, resp, err := g.client.Repositories.GetRepoTeams(ctx, g.Owner, g.Repository)
	return resp != nil && resp.StatusCode == http.StatusMethodNotAllowed &&
		err != nil && err.Error() == "repo is not owned by an organization"
}

// Adding an exclusive label removes the previous one in the same scope.
func checkExclusiveLabels(wanted, current []*giteasdk.Label) error {
	scopes := make(map[string]*giteasdk.Label)
	for _, label := range wanted {
		if scope := exclusiveScope(label); scope != "" {
			if other := scopes[scope]; other != nil && other.ID != label.ID {
				return fmt.Errorf("Gitea labels %q and %q share the exclusive scope %q", label.Name, other.Name, scope)
			}
			scopes[scope] = label
		}
	}
	for _, label := range current {
		scope := exclusiveScope(label)
		if other := scopes[scope]; other != nil && other.ID != label.ID {
			return fmt.Errorf("Gitea labels %q and %q share the exclusive scope %q", label.Name, other.Name, scope)
		}
	}
	return nil
}

func missingLabelIDs(wanted, current []*giteasdk.Label) []int64 {
	existing := make(map[int64]bool)
	for _, label := range current {
		existing[label.ID] = true
	}
	var ids []int64
	for _, label := range wanted {
		if !existing[label.ID] {
			ids = append(ids, label.ID)
		}
	}
	return ids
}

func exclusiveScope(label *giteasdk.Label) string {
	if label.Exclusive {
		if scope, name, ok := strings.CutLast(label.Name, "/"); ok && name != "" {
			return scope
		}
	}
	return ""
}
