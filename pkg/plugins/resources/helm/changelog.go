package helm

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
	"github.com/updatecli/updatecli/pkg/plugins/utils/redact"
	"go.yaml.in/yaml/v4"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"helm.sh/helm/v3/pkg/repo"
)

const (
	artifactHubChangesAnnotation = "artifacthub.io/changes"
	artifactHubLinksAnnotation   = "artifacthub.io/links"

	// CHANGELOGTEMPLATE contains helm chart changelog fallback template
	CHANGELOGTEMPLATE string = `
Remark: We couldn't identify a way to automatically retrieve changelog information.
Please use following information to take informed decision

{{ if .Name }}Helm Chart: {{ .Name }}{{ end }}
{{ if .Description }}{{ .Description }}{{ end }}
{{ if .Home }}Project Home: {{ .Home }}{{ end }}
{{ if .KubeVersion }}Require Kubernetes Version: {{ .KubeVersion }}{{end}}
{{ if .Created }}Version created on the {{ .Created }}{{ end}}
{{ if .Sources }}
Sources:
{{ range $index, $source := .Sources }}
* {{ $source }}
{{ end }}
{{ end }}
{{ if .URLs }}
URL:
{{ range $index, $url := .URLs }}
* {{ $url }}
{{ end }}
{{ end }}
`
)

// Changelog returns a rendered template with this chart version information
func (c Chart) Changelog(from, to string) *result.Changelogs {
	var index repo.IndexFile
	var err error
	// omitted counts the OCI chart versions in range that were left out to keep the requests bounded
	omitted := 0

	if strings.HasPrefix(c.spec.URL, "oci://") {
		// The versions can be registry tags, which encode build metadata, as the source's output
		from, to = ociTagToVersion(from), ociTagToVersion(to)

		ctx, cancel := context.WithTimeout(context.Background(), ociChangelogTimeout)
		defer cancel()

		// An OCI registry hosts no repository index, so one is built from the chart artifacts
		index, omitted, err = c.getOCIRepoIndex(ctx, from, to)
	} else {
		// TODO: propagate ctx when Changelog interface gains context.Context
		index, err = c.GetRepoIndexFromURL(context.TODO())
	}

	if err != nil {
		log.Debugf("failed to get helm repository index: %s", err)
		return nil
	}

	// Get picks the first match, so sort first: an OCI index keeps the registry's tag order.
	index.SortEntries()

	changelogs := c.getChangelogsFromArtifactHubAnnotations(index, from, to)

	if len(changelogs) > 0 {
		return withOmittedNote(changelogs, omitted, from)
	}

	log.Debugf("no changelog found in %s annotation for versions between %s and %s", artifactHubChangesAnnotation, from, to)

	// The forge releases are searched over the whole range, not the capped index, so none
	// of them were left out
	changelogs = c.getChangelogsFromForgeReleases(index, from, to)
	if len(changelogs) > 0 {
		return &changelogs
	}

	e, err := c.getTargetChartVersion(index, to)
	if err != nil {
		log.Debugf("failed to get helm chart information: %s", err)
		return nil
	}

	t := template.Must(template.New("changelog").Parse(CHANGELOGTEMPLATE))
	buffer := new(bytes.Buffer)

	type params struct {
		Name        string
		Description string
		Home        string
		KubeVersion string
		Created     string
		URLs        []string `json:"url"`
		Sources     []string
	}

	err = t.Execute(buffer, params{
		Name:        e.Name,
		Description: e.Description,
		Home:        e.Home,
		KubeVersion: e.KubeVersion,
		Created:     formatCreated(e.Created),
		URLs:        e.URLs,
		Sources:     e.Sources})

	if err != nil {
		log.Debugf("failed to render helm chart information: %s", err)
		return nil
	}

	changelog := buffer.String()
	return withOmittedNote(result.Changelogs{
		{
			Title:       from,
			Body:        changelog,
			PublishedAt: formatCreated(e.Created),
		},
	}, omitted, from)
}

// withOmittedNote adds an entry saying how many older chart versions the changelog leaves out,
// so a partial list doesn't read as the full history since "from".
func withOmittedNote(changelogs result.Changelogs, omitted int, from string) *result.Changelogs {
	if omitted > 0 {
		changelogs = append(changelogs, result.Changelog{
			Title: "Older versions",
			Body: fmt.Sprintf("%d chart versions released after %s aren't listed here, only the newest ones are read.",
				omitted, from),
		})
	}
	return &changelogs
}

/*
getTargetChartVersion returns the chart version the changelog leads to, "to" or else the found
version, which a fresh resource doesn't know. An empty version is never looked up, as the
index would answer its first entry, which may not be the target version.
*/
func (c Chart) getTargetChartVersion(index repo.IndexFile, to string) (*repo.ChartVersion, error) {
	for _, version := range []string{to, c.foundVersion.OriginalVersion} {
		if version == "" {
			continue
		}
		if e, err := index.Get(c.spec.Name, version); err == nil {
			return e, nil
		}
	}
	return nil, fmt.Errorf("no version %q of the chart %q found", to, c.spec.Name)
}

// formatCreated returns the creation time of a chart version, or nothing when it isn't known,
// as for an OCI chart pushed without a creation annotation.
func formatCreated(created time.Time) string {
	if created.IsZero() {
		return ""
	}
	return created.String()
}

func (c Chart) getChangelogsFromForgeReleases(index repo.IndexFile, from string, to string) result.Changelogs {

	chartVersion, err := index.Get(c.spec.Name, from)
	if err != nil {
		log.Debugf("failed to get helm chart information: %s", err)
		return nil
	}

	linksAnnotation, ok := chartVersion.Annotations[artifactHubLinksAnnotation]
	if !ok {
		log.Debugf("no %s annotation found in %s", artifactHubLinksAnnotation, from)
		return nil
	}
	type link struct {
		URL  string `yaml:"url"`
		Name string `yaml:"name"`
	}
	var links []link
	err = yaml.Unmarshal([]byte(linksAnnotation), &links)
	if err != nil {
		log.Debugf("failed to unmarshal %s annotation: %s", artifactHubLinksAnnotation, err)
		return nil
	}

	linkIndex := slices.IndexFunc(links, func(l link) bool {
		return l.Name == "Chart Source"
	})
	if linkIndex == -1 {
		log.Debugf("no chart source link found in %s annotation", artifactHubLinksAnnotation)
		return nil
	}

	chartSourceLink := links[linkIndex].URL
	log.Debugf("chart source link: %s", redact.URL(chartSourceLink))

	fromLongVersion := c.getLongVersion(from)
	releases := forge.Search(chartSourceLink, fromLongVersion, c.getLongVersion(to))
	if releases == nil {
		log.Debugf("no forge releases found for chart source link: %s", redact.URL(chartSourceLink))
		return nil
	}

	return c.excludeOtherReleases(*releases, fromLongVersion)
}

// excludeOtherReleases drops the release of the current version and the
// releases of other charts that share the repository.
func (c Chart) excludeOtherReleases(releases result.Changelogs, fromLongVersion string) result.Changelogs {
	return slices.DeleteFunc(releases, func(ch result.Changelog) bool {
		return !strings.HasPrefix(ch.Title, c.spec.Name) || ch.Title == fromLongVersion
	})
}

func (c Chart) getLongVersion(version string) string {
	return fmt.Sprintf("%s-%s", c.spec.Name, version)
}

func (c Chart) getChangelogsFromArtifactHubAnnotations(index repo.IndexFile, from string, to string) result.Changelogs {
	var changelogs result.Changelogs
	// versionAdded map is used to prevent duplicate changelog entries being
	// generated from index files that contain duplicate items with same version
	versionAdded := make(map[string]bool)
	for _, version := range index.Entries[c.spec.Name] {
		if _, ok := versionAdded[version.Version]; ok {
			continue
		}
		versionObj, err := semver.NewVersion(version.Version)
		if err != nil {
			continue
		}

		fromVersion, err := semver.NewVersion(from)
		if err != nil {
			continue
		}

		var toVersion *semver.Version
		if to != "" {
			toVersion, err = semver.NewVersion(to)
			if err != nil {
				continue
			}
		}

		if versionObj.GreaterThan(fromVersion) && (toVersion == nil || versionObj.LessThanEqual(toVersion)) {
			changesAnnotation, ok := version.Annotations[artifactHubChangesAnnotation]
			if ok {
				changelogs = append(changelogs, result.Changelog{
					Title:       version.Version,
					Body:        parseChangeAnnotation(changesAnnotation),
					PublishedAt: formatCreated(version.Created),
				})
				versionAdded[version.Version] = true
			}
		}
	}

	return changelogs
}

type change struct {
	Kind        string `yaml:"kind,omitempty"`
	Description string `yaml:"description,omitempty"`
}

func parseChangeAnnotation(changesAnnotation string) string {

	var changes []change
	var yamlData = []byte(changesAnnotation)
	// Try to unmarshal as a list of changes first
	err := yaml.Unmarshal(yamlData, &changes)
	if err != nil {
		// If that fails, try to unmarshal as a list of strings
		var simpleList []string
		err = yaml.Unmarshal(yamlData, &simpleList)
		if err != nil {
			log.Debugf("failed to unmarshal %s annotation: %s", artifactHubChangesAnnotation, err)
			return changesAnnotation
		}
		return renderSimpleList(simpleList)
	}

	return renderChanges(changes)
}

func renderSimpleList(list []string) string {
	var renderedList = "\n"
	for _, item := range list {
		renderedList += fmt.Sprintf("* %s\n", item)
	}
	return renderedList
}

func renderChanges(changes []change) string {
	var renderedChanges string
	changesByKind := make(map[string][]change)
	for _, ch := range changes {

		if _, ok := changesByKind[ch.Kind]; !ok {
			changesByKind[ch.Kind] = make([]change, 0)
		}
		changesByKind[ch.Kind] = append(changesByKind[ch.Kind], ch)
	}

	sortedKinds := slices.Sorted(maps.Keys(changesByKind))

	// Render changes in alphabetical order by kind
	for _, kind := range sortedKinds {
		renderedChanges += fmt.Sprintf("\n## %s\n\n", capitalize(kind))
		for _, ch := range changesByKind[kind] {
			renderedChanges += fmt.Sprintf("* %s\n", ch.Description)
		}
	}
	return renderedChanges
}

func capitalize(s string) string {
	if len(s) == 0 {
		return ""
	}

	capitalizer := cases.Title(language.English)
	first := []rune(s)[0]
	tail := []rune(s)[1:]

	return capitalizer.String(string(first)) + string(tail)

}
