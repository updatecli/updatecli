package reports

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/result"
)

const (
	// maxConsoleVulnerabilityIDs bounds the IDs listed per pipeline in the run summary,
	// the report holds them all.
	maxConsoleVulnerabilityIDs = 5
)

// pipelineVulnerabilities lists the known vulnerabilities of a pipeline, for the run summary.
type pipelineVulnerabilities struct {
	name            string
	vulnerabilities []result.Vulnerability
}

// RenderVulnerabilities returns the known vulnerabilities of the run, as found by the vulnerability
// scan: how many the updates fix or keep, and the pipelines fixing them or still having some. A
// target already up to date is scanned too, so the latest report holds its current state: its
// known vulnerabilities count as remaining although it updates nothing. The result ends without
// a new line.
func (r Reports) RenderVulnerabilities() string {
	b := &strings.Builder{}
	b.WriteString("Known vulnerabilities (osv.dev):\n")

	var fixing, vulnerable []pipelineVulnerabilities
	fixed, remaining := map[string]struct{}{}, map[string]struct{}{}
	scanned := false

	for _, report := range r {
		summary := report.Vulnerabilities
		if summary == nil {
			continue
		}
		scanned = true

		name := escapeConsole(report.Name)
		if len(summary.Fixed) > 0 {
			fixing = append(fixing, pipelineVulnerabilities{name: name, vulnerabilities: summary.Fixed})
		}
		if len(summary.Remaining) > 0 {
			vulnerable = append(vulnerable, pipelineVulnerabilities{name: name, vulnerabilities: summary.Remaining})
		}
		for _, v := range summary.Fixed {
			fixed[v.ID] = struct{}{}
		}
		for _, v := range summary.Remaining {
			remaining[v.ID] = struct{}{}
		}
	}

	if !scanned {
		b.WriteString("  No package was scanned: no source reports a package osv.dev knows.")
		return b.String()
	}

	fmt.Fprintf(b, "  * Fixed:\t%d in %d pipeline(s)\n", len(fixed), len(fixing))
	fmt.Fprintf(b, "  * Remaining:\t%d in %d pipeline(s)", len(remaining), len(vulnerable))

	writePipelineVulnerabilities(b, "Pipeline(s) fixing known vulnerabilities:", fixing)
	writePipelineVulnerabilities(b, "Pipeline(s) with remaining known vulnerabilities:", vulnerable)

	return b.String()
}

// writePipelineVulnerabilities writes a titled list of pipelines and their vulnerability IDs,
// sorted by pipeline name, nothing when the list is empty.
func writePipelineVulnerabilities(b *strings.Builder, title string, pipelines []pipelineVulnerabilities) {
	if len(pipelines) == 0 {
		return
	}

	sort.SliceStable(pipelines, func(i, j int) bool { return pipelines[i].name < pipelines[j].name })

	fmt.Fprintf(b, "\n\n  %s", title)
	for _, pipeline := range pipelines {
		// The most severe first, so the ones shown are the ones that matter most.
		vulnerabilities := slices.Clone(pipeline.vulnerabilities)
		slices.SortStableFunc(vulnerabilities, func(a, b result.Vulnerability) int {
			if c := cmp.Compare(result.SeverityRank(b.Severity), result.SeverityRank(a.Severity)); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})

		more := ""
		if len(vulnerabilities) > maxConsoleVulnerabilityIDs {
			more = fmt.Sprintf(" and %d more", len(vulnerabilities)-maxConsoleVulnerabilityIDs)
			vulnerabilities = vulnerabilities[:maxConsoleVulnerabilityIDs]
		}

		names := make([]string, 0, len(vulnerabilities))
		for _, v := range vulnerabilities {
			name := v.ID
			if v.Severity != "" {
				name += " [" + v.Severity + "]"
			}
			names = append(names, name)
		}

		fmt.Fprintf(b, "\n    * %s: %s%s", pipeline.name, escapeConsole(strings.Join(names, ", ")), more)
	}
}
