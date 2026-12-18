package result

import (
	"cmp"
	"slices"
	"strings"
)

var (
	// severityRanks orders the GitHub advisory severities, MEDIUM is an alias of MODERATE.
	severityRanks = map[string]int{
		"LOW":      1,
		"MODERATE": 2,
		"MEDIUM":   2,
		"HIGH":     3,
		"CRITICAL": 4,
	}
)

// Vulnerability identifies a known vulnerability.
type Vulnerability struct {
	// ID is the OSV ID of the vulnerability, such as "GHSA-cpwx-vrp4-4pq7".
	ID string
	// Severity is the highest severity published for the vulnerability by GitHub advisories:
	// LOW, MODERATE, HIGH or CRITICAL. Empty when unknown.
	Severity string `json:",omitempty"`
}

// SeverityRank orders severities, from 0 for an unknown one to 4 for CRITICAL.
func SeverityRank(severity string) int {
	return severityRanks[strings.ToUpper(strings.TrimSpace(severity))]
}

// Vulnerabilities holds the known vulnerabilities of the versions a target updates from and to,
// as reported by osv.dev.
type Vulnerabilities struct {
	// From is the version the target updates from. Empty when unknown, then Fixed is unknown too.
	From string `json:",omitempty"`
	// To is the version the target updates to.
	To string `json:",omitempty"`
	// Fixed holds the known vulnerabilities of the version the target updates from
	// that the version it updates to no longer has.
	Fixed []Vulnerability `json:",omitempty"`
	// Remaining holds the known vulnerabilities of the version the target updates to.
	Remaining []Vulnerability `json:",omitempty"`
}

// VulnerabilitySummary holds the known vulnerabilities of the updates of a pipeline, across its
// targets, so that pipelines fixing vulnerabilities, or updating to vulnerable versions, are
// found without reading every target.
type VulnerabilitySummary struct {
	// Fixed holds the known vulnerabilities the pipeline updates fix, sorted by ID, without duplicates.
	Fixed []Vulnerability `json:",omitempty"`
	// Remaining holds the known vulnerabilities the versions the pipeline updates to still have,
	// sorted by ID, without duplicates.
	Remaining []Vulnerability `json:",omitempty"`
}

// SummarizeVulnerabilities returns the known vulnerabilities of the scanned targets, or nil when
// no target was scanned. A summary with no vulnerability means targets were scanned and none were found.
func SummarizeVulnerabilities(targets []*Target) *VulnerabilitySummary {
	var summary *VulnerabilitySummary

	for _, target := range targets {
		if target == nil || target.Vulnerabilities == nil {
			continue
		}
		if summary == nil {
			summary = &VulnerabilitySummary{}
		}
		summary.Fixed = append(summary.Fixed, target.Vulnerabilities.Fixed...)
		summary.Remaining = append(summary.Remaining, target.Vulnerabilities.Remaining...)
	}

	if summary != nil {
		summary.Fixed = uniqueVulnerabilities(summary.Fixed)
		summary.Remaining = uniqueVulnerabilities(summary.Remaining)
	}

	return summary
}

// uniqueVulnerabilities returns the vulnerabilities sorted by ID, once each, with the highest
// severity seen for it, or nil when there are none.
func uniqueVulnerabilities(vulnerabilities []Vulnerability) []Vulnerability {
	if len(vulnerabilities) == 0 {
		return nil
	}

	slices.SortStableFunc(vulnerabilities, func(a, b Vulnerability) int {
		if c := cmp.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return cmp.Compare(SeverityRank(b.Severity), SeverityRank(a.Severity))
	})

	return slices.CompactFunc(vulnerabilities, func(a, b Vulnerability) bool { return a.ID == b.ID })
}
