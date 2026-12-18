package cve

import (
	"cmp"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Spec selects Amazon Linux packages for an "aws/cve" source or condition.
// A published fix does not establish that a host has installed it.
type Spec struct {
	// "cve" is required for sources. Conditions default to their source value.
	CVE string `yaml:",omitempty"`
	// "product" selects AL2023 or AL2.
	Product string `yaml:",omitempty" jsonschema:"required"`
	// "packages" selects exact package names. All requested names must exist.
	// Omit to include every listed package in the selected repositories.
	Packages []string `yaml:",omitempty"`
	// "repository" selects core or an AL2 Extra such as kernel-5.10.
	// Omit to include all repositories.
	Repository string `yaml:",omitempty"`
	// "status" defaults to fixed (all affected packages fixed, at least one fix).
	// Conditions also accept pending or no-fix-planned (any), or not-affected (all).
	Status string `yaml:",omitempty"`
	// "output" selects status (default), releasedate, advisory or advisoryurl.
	// Sources report no-fix-planned before pending when both occur.
	// releasedate is the last package's first fix date. Advisory outputs require
	// a single distinct advisory across all selected packages.
	Output string `yaml:",omitempty"`
	// "url" overrides the public CVE directory https://explore.alas.aws.amazon.com.
	URL string `yaml:",omitempty"`
}

const (
	outputReleaseDate = "releasedate"
	outputAdvisoryURL = "advisoryurl"
	outputAdvisory    = "advisory"
	outputStatus      = "status"
	fixed             = "fixed"
	pending           = "pending"
	unaffected        = "not-affected"
	noFix             = "no-fix-planned"
)

var (
	platforms = map[string]string{"AL2": "amzn2", "AL2023": "amzn2023"}
	cveID     = regexp.MustCompile(`^CVE-[0-9]{4}-[0-9]{4,}$`)
)

// Validate applies defaults and checks the package selectors and output.
func (s *Spec) Validate() error {
	s.URL = cmp.Or(s.URL, "https://explore.alas.aws.amazon.com")
	s.Output = cmp.Or(s.Output, outputStatus)
	s.Status = cmp.Or(s.Status, fixed)
	u, err := url.Parse(s.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("invalid CVE directory URL")
	}
	if s.CVE != "" && !cveID.MatchString(s.CVE) {
		return fmt.Errorf("invalid CVE identifier %q", s.CVE)
	}
	if platforms[s.Product] == "" {
		return fmt.Errorf("invalid product %q, expected AL2 or AL2023", s.Product)
	}
	if s.Repository != "" && (strings.TrimSpace(s.Repository) != s.Repository || (s.Product != "AL2" && s.Repository != "core")) {
		return fmt.Errorf("invalid repository %q for %s", s.Repository, s.Product)
	}
	for i, name := range s.Packages {
		if name == "" || name != strings.TrimSpace(name) || slices.Contains(s.Packages[:i], name) {
			return fmt.Errorf("invalid or duplicate package %q", name)
		}
	}
	if !slices.Contains([]string{fixed, pending, unaffected, noFix}, s.Status) {
		return fmt.Errorf("invalid status %q", s.Status)
	}
	if !slices.Contains([]string{outputStatus, outputReleaseDate, outputAdvisory, outputAdvisoryURL}, s.Output) {
		return fmt.Errorf("invalid output %q", s.Output)
	}
	return nil
}
