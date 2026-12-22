// Package forge finds release notes for a repository hosted on a known forge,
// whatever form its location takes: a repository URL, a git remote or a Go
// module path. Resources that only know where a project's sources live use it
// rather than detecting each forge themselves.
package forge

import (
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
	githubChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/github/v3"
	gitlabChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitlab"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
)

// provider describes how to find release notes on one kind of forge.
type provider struct {
	name string
	// matches reports whether the provider serves the host.
	matches func(host string) bool
	// fixedDepth reports that a repository is always the first two segments
	// after the host, as on GitHub and Gitea. GitLab groups can be nested, so
	// "gitlab.com/a/b/c" may be the project "a/b" or the project "a/b/c".
	fixedDepth bool
	// project returns the project path within the forge.
	project func(segments []string) (string, bool)
	// search returns the release notes between from and to.
	search func(repo Repository, project, from, to string) (result.Changelogs, error)
}

var providers = []provider{
	{
		name:       "GitHub",
		matches:    func(host string) bool { return host == "github.com" },
		fixedDepth: true,
		project:    ownerRepository,
		search: func(_ Repository, project, from, to string) (result.Changelogs, error) {
			owner, repository, _ := strings.Cut(project, "/")
			changelog := githubChangelog.Changelog{Owner: owner, Repository: repository}
			return changelog.Search(from, to)
		},
	},
	{
		name:       "Gitea",
		matches:    giteaChangelog.IsKnownHost,
		fixedDepth: true,
		project:    ownerRepository,
		search: func(repo Repository, project, from, to string) (result.Changelogs, error) {
			owner, repository, _ := strings.Cut(project, "/")
			changelog := giteaChangelog.Changelog{URL: repo.BaseURL(), Owner: owner, Repository: repository}
			return changelog.Search(from, to)
		},
	},
	{
		name:    "GitLab",
		matches: func(host string) bool { return host == "gitlab.com" },
		project: gitlabProject,
		search: func(repo Repository, project, from, to string) (result.Changelogs, error) {
			changelog := gitlabChangelog.Changelog{URL: repo.BaseURL(), Project: project}
			return changelog.Search(from, to)
		},
	},
}

// Search returns the release notes between from and to of the repository at
// rawURL, or nil when the repository isn't on a known forge or has no matching
// release. Use SearchModulePath for a Go module path instead.
func Search(rawURL, from, to string) *result.Changelogs {
	releases, _ := search(rawURL, from, to, false)
	return releases
}

// SearchModulePath is Search for a Go module path, such as
// "github.com/owner/repo/v2". It only searches forges where the module path
// tells which repository holds the module. handled is false when the forge
// can't be told, or the path can't be resolved without asking the host, so
// that the caller can resolve the module path to a repository URL first.
func SearchModulePath(module, from, to string) (releases *result.Changelogs, handled bool) {
	return search(module, from, to, true)
}

func search(rawURL, from, to string, modulePath bool) (*result.Changelogs, bool) {
	repo, ok := ParseRepository(rawURL)
	if !ok {
		return nil, false
	}

	for _, p := range providers {
		if !p.matches(repo.Host) {
			continue
		}
		if modulePath && !p.fixedDepth {
			return nil, false
		}

		project, ok := p.project(repo.Segments)
		if !ok {
			log.Debugf("no %s repository found in %q", p.name, redact.URL(rawURL))
			return nil, true
		}

		releases, err := p.search(repo, project, from, to)
		if err != nil {
			log.Debugf("searching %s releases for %s on %s: %s", p.name, project, repo.Host, err)
			return nil, true
		}
		if len(releases) == 0 {
			return nil, true
		}
		return &releases, true
	}

	return nil, false
}

// ownerRepository returns "owner/repository" from the first two segments,
// ignoring the rest of the path. Only the repository segment may end in ".git",
// as in "owner/repo.git/tree/main".
func ownerRepository(segments []string) (string, bool) {
	if len(segments) < 2 {
		return "", false
	}
	repository := strings.TrimSuffix(segments[1], ".git")
	if repository == "" {
		return "", false
	}
	return segments[0] + "/" + repository, true
}

// gitlabProject returns the full project path, which ends where GitLab's own
// pages start, at the "-" segment, such as in "group/project/-/releases".
// Only the project segment, the last one, may end in ".git": GitLab forbids
// group paths ending in ".git", so a path such as "group.git/sub/project"
// names no project and is rejected rather than read as "group/sub/project".
func gitlabProject(segments []string) (string, bool) {
	for i, segment := range segments {
		if segment == "-" {
			segments = segments[:i]
			break
		}
	}
	if len(segments) > 0 {
		last := len(segments) - 1
		project := strings.TrimSuffix(segments[last], ".git")
		segments = append(segments[:last:last], project)
		if project == "" {
			segments = segments[:last]
		}
	}
	for _, segment := range segments {
		if strings.HasSuffix(segment, ".git") {
			return "", false
		}
	}
	if len(segments) < 2 {
		return "", false
	}
	return strings.Join(segments, "/"), true
}
