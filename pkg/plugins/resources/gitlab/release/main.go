package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/log"
	gitlabChangelog "github.com/updatecli/updatecli/pkg/plugins/changelog/gitlab"
	"github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/client"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

/*
"gitlab/release" defines the specification for manipulating releases of a GitLab repository.
It can be used as a "source", a "condition", or a "target".
*/
type Spec struct {
	client.Spec `yaml:",inline,omitempty"`
	// "owner" defines the owner of the GitLab repository.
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
	// "repository" defines the name of the GitLab repository, for a specific owner.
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
	// "versionfilter" defines the version pattern and kind used to select the release, such as regex, semver or latest.
	//
	// compatible:
	//   * source
	//
	// default:
	//   kind: latest
	//
	VersionFilter version.Filter `yaml:",omitempty"`
	// "age" defines the minimum or maximum age of a release to be considered valid.
	//
	// compatible:
	//   * source
	//
	// remark:
	//   * it accepts a duration string such as "24h", "7d", "3w" or "1y".
	//   * the age of a release is its release date, or its creation date for a release
	//     published without one.
	//   * when no release matches the age filter yet, the source is skipped instead of failing.
	//
	Age age.Spec `yaml:",omitempty"`
	// "title" defines the title of the GitLab release.
	//
	// compatible:
	//   * target
	//
	// default:
	//   the value of "tag".
	//
	Title string `yaml:",omitempty"`
	// "tag" defines the tag of the GitLab release.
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
	// "commitish" defines the commit-ish of the GitLab release, such as a branch name or a commit sha.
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
	// "description" defines the description of the new GitLab release.
	//
	// compatible:
	//   * target
	//
	// remark:
	//   * Updatecli appends a credit line to the description.
	//
	Description string `yaml:",omitempty"`
	// "draft" defines if the release is a draft release.
	//
	// compatible:
	//   * target
	//
	// default:
	//   false
	//
	Draft bool `yaml:",omitempty"`
	// "prerelease" defines if the release is a pre-release.
	//
	// compatible:
	//   * target
	//
	// default:
	//   false
	//
	Prerelease bool `yaml:",omitempty"`
}

const (
	// #nosec g101
	// updatecliCredits contains the message displayed at the end of a newly credit release
	updatecliCredits string = "Made with ❤️️ by updatecli"
)

// Gitlab contains information to interact with GitLab api
type Gitlab struct {
	// spec contains inputs coming from updatecli configuration
	spec Spec
	// client handle the api authentication
	client       client.Client
	foundVersion version.Version
	// Holds the "valid" version.filter, that might be different than the user-specified filter (Spec.VersionFilter)
	versionFilter version.Filter
}

// New returns a new valid GitLab object.
func New(spec interface{}) (*Gitlab, error) {
	var s Spec
	var clientSpec client.Spec

	// mapstructure.Decode cannot handle embedded fields
	// hence we decode it in two steps
	err := mapstructure.Decode(spec, &clientSpec)
	if err != nil {
		return &Gitlab{}, err
	}

	err = mapstructure.Decode(spec, &s)
	if err != nil {
		return &Gitlab{}, nil
	}

	s.Spec = clientSpec

	err = s.Validate()

	if err != nil {
		return &Gitlab{}, err
	}

	c, err := client.New(clientSpec)

	if err != nil {
		return &Gitlab{}, err
	}

	newFilter, err := s.VersionFilter.Init()
	if err != nil {
		return &Gitlab{}, err
	}
	s.VersionFilter = newFilter

	g := Gitlab{
		spec:          s,
		client:        c,
		versionFilter: newFilter,
	}

	return &g, nil
}

// SearchReleases retrieves the release tags from a remote GitLab repository, keeping
// only the ones released inside the provided age window. The returned tags are ordered
// from the oldest to the most recent one, as expected by the version filters.
func (g *Gitlab) SearchReleases(releaseAge age.Spec) ([]string, error) {
	results := []string{}
	// Tracks whether the repository publishes releases at all, so that a running
	// cooldown isn't reported as a repository without any release.
	foundRelease := false
	releases, err := gitlabChangelog.ListReleases(g.client, g.getPID())
	if err != nil {
		return nil, err
	}

	for _, release := range releases {
		foundRelease = true

		if !releaseAge.IsZero() {
			date, ok := gitlabChangelog.ReleaseDate(release)
			if !ok {
				log.Debugf("ignoring release %q, which carries no date, as the age filter cannot be applied to it", release.TagName)
				continue
			}
			if !releaseAge.Matches(date) {
				log.Debugf("ignoring release %q, dated %s, as outside of the age window", release.TagName, date)
				continue
			}
		}

		results = append(results, release.TagName)
	}

	/*
		The repository does publish releases but the age filter discarded every one of
		them, which means the release we would have returned is still cooling down.
		That's not a lookup failure, so the sentinel lets the caller skip rather than
		fail.
	*/
	if !releaseAge.IsZero() && foundRelease && len(results) == 0 {
		return nil, fmt.Errorf("%w for the GitLab releases of %s", age.ErrNoVersionMatchingAge, g.getPID())
	}

	// GitLab returns the most recent release first, while the version filters expect
	// the oldest one first, such as when they pick the last element for the "latest"
	// kind. Reversing the whole list, rather than each page, keeps the releases ordered
	// across page boundaries too.
	slices.Reverse(results)

	return results, nil
}

func (s Spec) Validate() error {
	gotError := false
	missingParameters := []string{}

	if len(s.Owner) == 0 {
		gotError = true
		missingParameters = append(missingParameters, "owner")
	}

	if len(s.Repository) == 0 {
		gotError = true
		missingParameters = append(missingParameters, "repository")
	}

	if err := s.Age.Validate(); err != nil {
		gotError = true
		log.Errorln(err)
	}

	if len(missingParameters) > 0 {
		log.Errorf("missing parameter(s) [%s]", strings.Join(missingParameters, ","))
	}

	if gotError {
		return fmt.Errorf("wrong GitLab configuration")
	}

	return nil
}

// ReportConfig returns a new configuration with only the necessary fields
// to identify the resource without any sensitive information
// and context specific data.
func (g *Gitlab) ReportConfig() interface{} {
	return Spec{
		Owner: g.spec.Owner,
		Spec: client.Spec{
			URL: redact.URL(g.spec.URL),
		},
		Repository:    g.spec.Repository,
		VersionFilter: g.spec.VersionFilter,
		Age:           g.spec.Age,
		Tag:           g.spec.Tag,
	}
}

func (g *Gitlab) getPID() string {
	return strings.Join([]string{
		g.spec.Owner,
		g.spec.Repository}, "/")
}
