// Package refs provides branch and tag sources and existence conditions.
package refs

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/resources/tangled/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	api "tangled.org/core/api/org_tangled"
)

const (
	Branch = "tangled/branch"
	Tag    = "tangled/tag"
)

type Spec struct {
	client.RepoSpec `yaml:",inline" mapstructure:",squash"`
	// "versionfilter" selects a branch or tag by name for sources. Defaults to latest.
	VersionFilter version.Filter `yaml:",omitempty"`
	// "branch" overrides the source value for a branch existence condition.
	Branch string `yaml:",omitempty"`
	// "tag" overrides the source value for a tag existence condition.
	Tag string `yaml:",omitempty"`
}

type Resource struct {
	client *client.Client
	spec   Spec
	kind   string
}

func New(kind string, raw any) (*Resource, error) {
	var s Spec
	if err := mapstructure.Decode(raw, &s); err != nil {
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	filter, err := s.VersionFilter.Init()
	if err != nil {
		return nil, err
	}
	s.VersionFilter = filter
	return &Resource{client: client.New(s.RepoSpec), spec: s, kind: kind}, nil
}

func (r *Resource) names(ctx context.Context) ([]string, error) {
	repo, err := r.client.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	index := r.client.Index()
	var names []string
	var cursor string
	for {
		var next *string
		switch r.kind {
		case Branch:
			page, err := api.TempGitListBranches(ctx, index, cursor, 100, repo.DID)
			if err != nil {
				return nil, err
			}
			for _, branch := range page.Branches {
				if branch != nil {
					names = append(names, branch.Name)
				}
			}
			next = page.Cursor
		case Tag:
			page, err := api.TempGitListTags(ctx, index, cursor, 100, repo.DID)
			if err != nil {
				return nil, err
			}
			for _, tag := range page.Tags {
				if tag != nil {
					names = append(names, tag.Name)
				}
			}
			next = page.Cursor
		}
		if next == nil || *next == "" {
			break
		}
		if *next == cursor {
			return nil, fmt.Errorf("repeated cursor listing %s", r.kind)
		}
		cursor = *next
	}
	// Bobbin lists newest first. Updatecli's latest filter takes the last entry.
	slices.Reverse(names)
	return names, nil
}

func (r *Resource) Source(ctx context.Context, _ pathresolver.Resolver, out *result.Source) error {
	names, err := r.names(ctx)
	if err != nil {
		return fmt.Errorf("listing %s: %w", r.kind, err)
	}
	match, err := r.spec.VersionFilter.Search(names)
	if err != nil {
		return fmt.Errorf("selecting %s matching %q: %w", r.kind, r.spec.VersionFilter.Pattern, err)
	}
	if match.GetVersion() == "" {
		return fmt.Errorf("selecting %s matching %q: empty reference name", r.kind, r.spec.VersionFilter.Pattern)
	}
	out.Information = match.GetVersion()
	out.Result = result.SUCCESS
	out.Description = fmt.Sprintf("Found %s %q", r.kind, out.Information)
	return nil
}

func (r *Resource) Condition(ctx context.Context, source string, _ scm.ScmHandler, _ pathresolver.Resolver) (bool, string, error) {
	name := source
	if r.kind == Branch && r.spec.Branch != "" {
		name = r.spec.Branch
	} else if r.kind == Tag && r.spec.Tag != "" {
		name = r.spec.Tag
	}
	names, err := r.names(ctx)
	if err != nil {
		return false, "", err
	}
	if slices.Contains(names, name) {
		return true, fmt.Sprintf("Found %s %q", r.kind, name), nil
	}
	return false, fmt.Sprintf("No %s named %q", r.kind, name), nil
}

func (r *Resource) Target(context.Context, string, scm.ScmHandler, pathresolver.Resolver, bool, *result.Target) error {
	return fmt.Errorf("%s does not support targets", r.kind)
}

func (r *Resource) Changelog(string, string) *result.Changelogs { return nil }
func (r *Resource) ReportConfig() any                           { return r.spec }
