package reports

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/updatecli/updatecli/pkg/core/result"
)

// vulns returns vulnerabilities without severity.
func vulns(ids ...string) []result.Vulnerability {
	vulnerabilities := make([]result.Vulnerability, 0, len(ids))
	for _, id := range ids {
		vulnerabilities = append(vulnerabilities, result.Vulnerability{ID: id})
	}
	return vulnerabilities
}

func TestRenderVulnerabilities(t *testing.T) {
	tests := []struct {
		name     string
		reports  Reports
		expected string
	}{
		{
			name:    "no package scanned",
			reports: Reports{{Name: "Bump nginx"}},
			expected: `Known vulnerabilities (osv.dev):
  No package was scanned: no source reports a package osv.dev knows.`,
		},
		{
			name:    "scanned without known vulnerabilities",
			reports: Reports{{Name: "Bump jinja2", Vulnerabilities: &result.VulnerabilitySummary{}}},
			expected: `Known vulnerabilities (osv.dev):
  * Fixed:	0 in 0 pipeline(s)
  * Remaining:	0 in 0 pipeline(s)`,
		},
		{
			name: "pipelines fixing and keeping vulnerabilities",
			reports: Reports{
				{Name: "Bump log4j", Vulnerabilities: &result.VulnerabilitySummary{Remaining: vulns("GHSA-log4")}},
				{Name: "Bump nginx"},
				{Name: "Bump jinja2", Vulnerabilities: &result.VulnerabilitySummary{Fixed: vulns("GHSA-a", "GHSA-b"), Remaining: vulns("GHSA-log4")}},
				{Name: "Bump goutils", Vulnerabilities: &result.VulnerabilitySummary{Fixed: vulns("GHSA-a")}},
			},
			expected: `Known vulnerabilities (osv.dev):
  * Fixed:	2 in 2 pipeline(s)
  * Remaining:	1 in 2 pipeline(s)

  Pipeline(s) fixing known vulnerabilities:
    * Bump goutils: GHSA-a
    * Bump jinja2: GHSA-a, GHSA-b

  Pipeline(s) with remaining known vulnerabilities:
    * Bump jinja2: GHSA-log4
    * Bump log4j: GHSA-log4`,
		},
		{
			name: "long lists and control characters",
			reports: Reports{{
				Name:            "Bump\x1b[31m stdlib",
				Vulnerabilities: &result.VulnerabilitySummary{Fixed: vulns("GO-1", "GO-2", "GO-3", "GO-4", "GO-5", "GO-6", "GO-7")},
			}},
			expected: `Known vulnerabilities (osv.dev):
  * Fixed:	7 in 1 pipeline(s)
  * Remaining:	0 in 0 pipeline(s)

  Pipeline(s) fixing known vulnerabilities:
    * Bump\x1b[31m stdlib: GO-1, GO-2, GO-3, GO-4, GO-5 and 2 more`,
		},
		{
			name: "severities shown, the most severe first",
			reports: Reports{{
				Name: "Bump jinja2",
				Vulnerabilities: &result.VulnerabilitySummary{Fixed: []result.Vulnerability{
					{ID: "GHSA-a", Severity: "LOW"},
					{ID: "GHSA-b"},
					{ID: "GHSA-c", Severity: "CRITICAL"},
					{ID: "GHSA-d", Severity: "MODERATE"},
					{ID: "GHSA-e", Severity: "HIGH"},
					{ID: "GHSA-f", Severity: "HIGH"},
				}},
			}},
			expected: `Known vulnerabilities (osv.dev):
  * Fixed:	6 in 1 pipeline(s)
  * Remaining:	0 in 0 pipeline(s)

  Pipeline(s) fixing known vulnerabilities:
    * Bump jinja2: GHSA-c [CRITICAL], GHSA-e [HIGH], GHSA-f [HIGH], GHSA-d [MODERATE], GHSA-a [LOW] and 1 more`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.reports.RenderVulnerabilities())
		})
	}
}
