package dockerimage

import (
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

const (
	/*
		AutodiscoveryManifestTemplate defines the "currenttagage" Go template, which autodiscovery
		crawlers generating dockerimage sources render, at the end of their "conditions" section,
		with a CurrentTagAgeCondition. It renders nothing when the condition is zero.

		The condition is inverted: it fails, and so stops the pipeline, while the registry dates
		the current tag within the minimum age, that is while it's younger. A current tag the
		registry doesn't date, such as a distroless one, can't be held back, so it lets the update
		run: the source never selects an undated tag. Neither can a current tag the registry
		doesn't list, such as one only pushed to a mirror the image is mapped from: holding it
		back would skip the update on every run, as it never reaches the minimum age. An error
		from the registry still fails the condition, so that wrong credentials aren't hidden.

			tmpl, err := template.New("manifest").Parse(age.ManifestTemplate + dockerimage.AutodiscoveryManifestTemplate + myCrawlerTemplate)
	*/
	AutodiscoveryManifestTemplate = `{{- define "currenttagage" }}
{{- if not .IsZero }}
  {{ .ID }}:
    name: 'Test if Docker image "{{ .Image }}:{{ .Tag }}" is older than {{ .Age.Maximum }}'
    kind: 'dockerimage'
    disablesourceinput: true
    failwhen: true
    spec:
      image: '{{ .Image }}'
      tag: '{{ .Tag }}'
      {{- if .Architecture }}
      architecture: '{{ .Architecture }}'
      {{- end }}
      {{- if .Username }}
      username: '{{ .Username }}'
      {{- end }}
      {{- if .Password }}
      password: '{{ .Password }}'
      {{- end }}
      {{- if .Token }}
      token: '{{ .Token }}'
      {{- end }}
{{- template "age" .Age }}
{{- end }}
{{- end }}`
)

// CurrentTagAgeCondition defines the condition holding back an update until the current tag of an
// image reaches the minimum age, rendered by the "currenttagage" template.
type CurrentTagAgeCondition struct {
	// ID is the condition ID
	ID string
	// Image is the image whose tags the source looks up
	Image string
	// Tag is the current tag
	Tag string
	// Architecture is the platform the source dates, when it sets one
	Architecture string
	// Username, Password and Token are the registry credentials of the source
	Username string
	Password string
	Token    string
	// Age holds, as a maximum age, the minimum age the current tag must reach. The condition is
	// only rendered when it's set.
	Age age.Spec
}

// NewCurrentTagAgeCondition returns the condition with the given ID holding back the update of
// the tag source an autodiscovery crawler generates from sourceSpec, until the current tag reaches
// the minimum age held by currentTagAge, as AutodiscoveryVersionPattern returns it. The condition
// looks the tag up as the source does. It's zero without a tag source, when sourceSpec is nil:
// only the digest of the current tag is then updated, which isn't age filtered.
func NewCurrentTagAgeCondition(id string, sourceSpec *Spec, tag string, currentTagAge age.Spec) CurrentTagAgeCondition {
	if sourceSpec == nil {
		return CurrentTagAgeCondition{}
	}

	return CurrentTagAgeCondition{
		ID:       id,
		Image:    sourceSpec.Image,
		Tag:      tag,
		Username: sourceSpec.Username,
		Password: sourceSpec.Password,
		Token:    sourceSpec.Token,
		Age:      currentTagAge,
	}
}

// WithArchitecture returns the condition dating the current tag for the platform the source dates.
func (c CurrentTagAgeCondition) WithArchitecture(architecture string) CurrentTagAgeCondition {
	c.Architecture = architecture
	return c
}

// IsZero returns true if the condition must not be rendered.
func (c CurrentTagAgeCondition) IsZero() bool {
	return c.Age.IsZero()
}

// ValidateAutodiscoveryAge checks the age filter of an autodiscovery crawler generating
// dockerimage sources, filter being the version filter set in the crawler spec.
func ValidateAutodiscoveryAge(ageFilter age.AutodiscoverySpec, filter version.Filter) error {
	if err := ageFilter.Validate(); err != nil {
		return fmt.Errorf("wrong age spec: %w", err)
	}

	// The generated sources would all fail, see checkAgeFilter
	if !ageFilter.Spec.IsZero() && filter.Kind == version.LATESTVERSIONKIND {
		return errAgeNeedsOrderedFilter
	}

	return nil
}

/*
AutodiscoveryVersionPattern returns the version filter pattern of a dockerimage source an
autodiscovery crawler generates from the version filter set in its spec and the current tag, and
the minimum age the current tag must reach before the update runs, as the maximum age of a
CurrentTagAgeCondition. fallback is the pattern used when none can be built from the current tag.

An age filter holding back the newest tags makes the source fall back to the newest tag old enough,
which can be lower than the current one. Unless a downgrade is allowed, the pattern rejects the
tags lower than the current one. When it can't, such as for a kind not ordering tags by their value
like "regex", or a current tag that isn't a version of the kind, the update waits for the current
tag to reach the minimum age instead. As the current tag itself then matches the age filter, a
kind ordering tags, such as "time" or "lex", picks a tag at least as new as the current one. The
kind "regex" picks the last matching tag the registry lists, which may still be an older one. A
maximum age isn't checked, as it only holds back the tags older than it, never the newest ones.
*/
func AutodiscoveryVersionPattern(ageFilter age.AutodiscoverySpec, filter version.Filter, tag, fallback string) (string, age.Spec) {
	pattern, err := ageFilter.GreaterThanPattern(&filter, tag)
	if err != nil {
		log.Debugf("building version filter pattern: %s", err)
		pattern = fallback
	}

	if ageFilter.Minimum == "" || ageFilter.DowngradeAllowed() || (err == nil && filter.CanBoundWithoutDowngrade(tag)) {
		return pattern, age.Spec{}
	}

	return pattern, age.Spec{Maximum: ageFilter.Minimum}
}
