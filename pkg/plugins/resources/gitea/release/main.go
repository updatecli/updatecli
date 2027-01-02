package release

import (
	"context"
	"fmt"
	"strings"

	"github.com/drone/go-scm/scm"
	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/log"
	giteaChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitea"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitea/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

/*
"gitea/release" defines the specification for manipulating releases of a Gitea repository.
It can be used as a "source", a "condition", or a "target".
*/
type Spec struct {
	client.Spec `yaml:",inline,omitempty"`
	// "owner" defines the owner of the Gitea repository.
	//
	// compatible:
	//   * source
	//   * condition
	//   * target
	//
	// example:
	//   * owner: updatecli
	//
	Owner string `yaml:",omitempty" jsonschema:"required"`
	// "repository" defines the name of the Gitea repository for a specific owner.
	//
	// compatible:
	//   * source
	//   * condition
	//   * target
	//
	// example:
	//   * repository: updatecli
	//
	Repository string `yaml:",omitempty" jsonschema:"required"`
	// "versionfilter" defines the version pattern and kind used to select a release tag.
	//
	// compatible:
	//   * source
	//
	// default:
	//   kind: latest
	//
	// remark:
	//   * accepted kinds include "latest", "semver" and "regex".
	//
	// example:
	//   * versionfilter:
	//       kind: semver
	//       pattern: "~1.2"
	//
	VersionFilter version.Filter `yaml:",omitempty"`
	// "typefilter" defines which release types to retrieve before applying "versionfilter".
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   * when unset, releases and prereleases are considered, but drafts are ignored.
	//
	// remark:
	//   * when "release", "prerelease" and "draft" are all false, only stable releases are considered.
	//
	// example:
	//   * typefilter:
	//       release: true
	//
	TypeFilter *TypeFilter `yaml:",omitempty" json:",omitempty"`
	// "age" defines the minimum and maximum age of a release to be considered valid.
	//
	// compatible:
	//   * source
	//
	// remark:
	//   * "minimum" and "maximum" accept a duration string such as "24h", "7d", "3w", "1mo" or "1y".
	//   * accepted units are "h" for hours, "d" for days, "w" for weeks, "mo" for months and "y" for years.
	//     A unit is required.
	//   * when every release is filtered out by its age, the source is skipped instead of failing.
	//
	// example:
	//   * age:
	//       minimum: 7d
	//
	Age age.Spec `yaml:",omitempty"`
	// "title" defines the title of the Gitea release.
	//
	// compatible:
	//   * target
	//
	// default:
	//   the value of "tag".
	//
	Title string `yaml:",omitempty"`
	// "tag" defines the tag of the Gitea release.
	//
	// compatible:
	//   * condition
	//   * target
	//
	// default:
	//   the output of the associated source.
	//
	// example:
	//   * tag: v1.0.0
	//
	Tag string `yaml:",omitempty"`
	// "commitish" defines the commit-ish used to create the release tag, such as a branch name or a commit sha.
	//
	// compatible:
	//   * target
	//
	// default:
	//   main
	//
	// example:
	//   * commitish: main
	//
	Commitish string `yaml:",omitempty"`
	// "description" defines the description of the release.
	//
	// compatible:
	//   * target
	//
	// remark:
	//   * Updatecli appends a credit line to the description.
	//
	Description string `yaml:",omitempty"`
	// "draft" defines whether the release is a draft.
	//
	// compatible:
	//   * target
	//
	// default:
	//   false
	//
	Draft bool `yaml:",omitempty"`
	// "prerelease" defines whether the release is a pre-release.
	//
	// compatible:
	//   * target
	//
	// default:
	//   false
	//
	Prerelease bool `yaml:",omitempty"`
}

// TypeFilter selects releases by their status on Gitea, independently of the tag name.
type TypeFilter struct {
	// "release" defines whether stable releases are considered.
	Release bool `yaml:",omitempty"`
	// "prerelease" defines whether pre-releases are considered.
	Prerelease bool `yaml:",omitempty"`
	// "draft" defines whether draft releases are considered.
	Draft bool `yaml:",omitempty"`
}

func (f *TypeFilter) matches(release *scm.Release) bool {
	if f == nil {
		return !release.Draft
	}
	switch {
	case release.Draft:
		return f.Draft
	case release.Prerelease:
		return f.Prerelease
	default:
		return f.Release
	}
}

const (
	// #nosec g101
	// updatecliCredits contains the message displayed at the end of a newly credit release
	updatecliCredits string = "Made with ❤️️ by updatecli"
)

// Gitea contains information to interact with Gitea api
type Gitea struct {
	// spec contains inputs coming from updatecli configuration
	spec Spec
	// client handle the api authentication
	client       client.Client
	foundVersion version.Version
	// Holds the "valid" version.filter, that might be different than the user-specified filter (Spec.VersionFilter)
	versionFilter version.Filter
}

// New returns a new valid GitHub object.
func New(spec interface{}) (*Gitea, error) {
	var s Spec
	var clientSpec client.Spec

	// mapstructure.Decode cannot handle embedded fields
	// hence we decode it in two steps
	err := mapstructure.Decode(spec, &clientSpec)
	if err != nil {
		return &Gitea{}, err
	}

	err = mapstructure.Decode(spec, &s)
	if err != nil {
		return &Gitea{}, err
	}

	err = clientSpec.Validate()
	if err != nil {
		return &Gitea{}, err
	}

	err = clientSpec.Sanitize()
	if err != nil {
		return &Gitea{}, err
	}

	s.Spec = clientSpec

	err = s.Validate()

	if err != nil {
		return &Gitea{}, err
	}

	c, err := client.New(clientSpec)

	if err != nil {
		return &Gitea{}, err
	}

	newFilter, err := s.VersionFilter.Init()
	if err != nil {
		return &Gitea{}, err
	}
	s.VersionFilter = newFilter
	if s.TypeFilter != nil && *s.TypeFilter == (TypeFilter{}) {
		s.TypeFilter = &TypeFilter{Release: true}
	}

	g := Gitea{
		spec:          s,
		client:        c,
		versionFilter: newFilter,
	}

	return &g, nil
}

// SearchReleases retrieves the release tags matching the type filter and age window.
func (g *Gitea) SearchReleases(ctx context.Context, releaseAge age.Spec) ([]string, error) {
	results, _, err := g.searchReleases(ctx, releaseAge)
	return results, err
}

// searchReleases returns the matching tags with and without the age filter so callers
// can tell a release still cooling down from a version filter matching no release.
func (g *Gitea) searchReleases(ctx context.Context, releaseAge age.Spec) ([]string, []string, error) {
	releases, err := g.listReleases(ctx)
	if err != nil {
		return nil, nil, err
	}

	results := []string{}
	published := []string{}
	// The API returns newest first. Reverse all pages together so version filters
	// receive the oldest releases first.
	for i := len(releases) - 1; i >= 0; i-- {
		if !g.spec.TypeFilter.matches(releases[i]) {
			continue
		}
		published = append(published, releases[i].Tag)
		date := giteaChangelog.ReleaseDate(releases[i])
		if !releaseAge.Matches(date) {
			log.Debugf("ignoring release %q, dated %s, as outside of the age window", releases[i].Tag, date)
			continue
		}
		results = append(results, releases[i].Tag)
	}

	return results, published, nil
}

// listReleases retrieves release metadata without applying source filters.
func (g *Gitea) listReleases(ctx context.Context) ([]*scm.Release, error) {
	return giteaChangelog.ListReleases(ctx, g.client, g.spec.Owner, g.spec.Repository)
}

func (s Spec) Validate() error {
	gotError := false
	missingParameters := []string{}

	err := s.Spec.Validate()

	if err != nil {
		log.Errorln(err)
		gotError = true
	}

	if len(s.Owner) == 0 {
		gotError = true
		missingParameters = append(missingParameters, "owner")
	}

	if len(s.Repository) == 0 {
		gotError = true
		missingParameters = append(missingParameters, "repository")
	}

	if err := s.Age.Validate(); err != nil {
		log.Errorln(err)
		gotError = true
	}

	if len(missingParameters) > 0 {
		log.Errorf("missing parameter(s) [%s]", strings.Join(missingParameters, ","))
	}

	if gotError {
		return fmt.Errorf("wrong gitea configuration")
	}

	return nil
}

// ReportConfig returns a new configuration with only the necessary configuration fields
// to identify the resource without any sensitive information
func (g *Gitea) ReportConfig() interface{} {
	return Spec{
		Owner:      g.spec.Owner,
		Repository: g.spec.Repository,
		Tag:        g.spec.Tag,
		Spec: client.Spec{
			URL: redact.URL(g.spec.URL),
		},
		VersionFilter: g.spec.VersionFilter,
		TypeFilter:    g.spec.TypeFilter,
		Age:           g.spec.Age,
	}
}
