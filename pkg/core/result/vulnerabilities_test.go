package result

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSummarizeVulnerabilities(t *testing.T) {
	a := Vulnerability{ID: "GHSA-a", Severity: "HIGH"}
	b := Vulnerability{ID: "GHSA-b", Severity: "LOW"}
	c := Vulnerability{ID: "GHSA-c"}
	g := Vulnerability{ID: "GO-1"}

	tests := []struct {
		name     string
		targets  []*Target
		expected *VulnerabilitySummary
	}{
		{name: "no target"},
		{name: "no target scanned", targets: []*Target{{}, nil}},
		{
			name:     "scanned without known vulnerabilities",
			targets:  []*Target{{Vulnerabilities: &Vulnerabilities{From: "1.0", To: "1.1"}}, {}},
			expected: &VulnerabilitySummary{},
		},
		{
			name: "vulnerabilities of every target, sorted, without duplicates",
			targets: []*Target{
				{Vulnerabilities: &Vulnerabilities{Fixed: []Vulnerability{b, a}, Remaining: []Vulnerability{g}}},
				{},
				{Vulnerabilities: &Vulnerabilities{Fixed: []Vulnerability{a}, Remaining: []Vulnerability{g, c}}},
			},
			expected: &VulnerabilitySummary{Fixed: []Vulnerability{a, b}, Remaining: []Vulnerability{c, g}},
		},
		{
			name: "the highest severity seen wins",
			targets: []*Target{
				{Vulnerabilities: &Vulnerabilities{Fixed: []Vulnerability{{ID: "GHSA-a"}}}},
				{Vulnerabilities: &Vulnerabilities{Fixed: []Vulnerability{{ID: "GHSA-a", Severity: "MODERATE"}, a}}},
			},
			expected: &VulnerabilitySummary{Fixed: []Vulnerability{a}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, SummarizeVulnerabilities(tt.targets))
		})
	}
}

func TestSummarizeVulnerabilitiesLeavesTargetsUnchanged(t *testing.T) {
	fixed := []Vulnerability{{ID: "GHSA-b"}, {ID: "GHSA-a"}, {ID: "GHSA-a"}}
	target := &Target{Vulnerabilities: &Vulnerabilities{Fixed: fixed}}

	SummarizeVulnerabilities([]*Target{target})

	assert.Equal(t, []Vulnerability{{ID: "GHSA-b"}, {ID: "GHSA-a"}, {ID: "GHSA-a"}}, target.Vulnerabilities.Fixed)
}

func TestSeverityRank(t *testing.T) {
	assert.Equal(t, 0, SeverityRank(""))
	assert.Equal(t, 0, SeverityRank("unknown"))
	assert.Equal(t, 1, SeverityRank("low"))
	assert.Equal(t, 2, SeverityRank("MEDIUM"))
	assert.Equal(t, SeverityRank("MODERATE"), SeverityRank("MEDIUM"))
	assert.Equal(t, 4, SeverityRank(" CRITICAL "))
}
