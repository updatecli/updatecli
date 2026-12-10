package version

import (
	"fmt"
	"sort"
	"strings"

	pep440 "github.com/aquasecurity/go-pep440-version"
	"github.com/updatecli/updatecli/pkg/core/log"
)

// Pep440 filters versions using PEP 440 specifier syntax (e.g. ">=1.0,<2.0").
type Pep440 struct {
	Constraint   string
	versions     []pep440.Version
	FoundVersion Version
}

// Init parses each version string and retains those that are valid PEP 440 versions.
func (p *Pep440) Init(versions []string) error {
	for _, raw := range versions {
		v, err := pep440.Parse(raw)
		if err != nil {
			log.Debugf("Skipping %q because %s", raw, err)
			continue
		}
		p.versions = append(p.versions, v)
	}

	if len(p.versions) > 0 {
		return nil
	}

	return ErrNoValidPep440VersionFound
}

// Sort orders versions descending so the newest is first.
func (p *Pep440) Sort() {
	sort.Slice(p.versions, func(i, j int) bool {
		return p.versions[i].Compare(p.versions[j]) > 0
	})
}

// Search returns the highest version satisfying the constraint, or the highest
// version overall when Constraint is empty or "*".
func (p *Pep440) Search(versions []string) error {
	if len(versions) == 0 {
		return ErrNoVersionsFound
	}

	if err := p.Init(versions); err != nil {
		log.Error(err)
		return err
	}

	p.Sort()

	if p.Constraint == "" || p.Constraint == "*" {
		// Prefer stable versions over pre-releases.
		for _, v := range p.versions {
			if !v.IsPreRelease() {
				p.FoundVersion.ParsedVersion = v.String()
				p.FoundVersion.OriginalVersion = v.Original()
				return nil
			}
		}
		// Fall back to highest pre-release if no stable version exists.
		p.FoundVersion.ParsedVersion = p.versions[0].String()
		p.FoundVersion.OriginalVersion = p.versions[0].Original()
		return nil
	}

	specifiers, err := pep440.NewSpecifiers(p.Constraint)
	if err != nil {
		// Normalize the xerrors-typed error from the pep440 library to a standard error type.
		return fmt.Errorf("%s", err)
	}

	// A pre-release only qualifies once no stable version satisfies the constraint.
	for _, v := range p.versions {
		if specifiers.Check(v) && !v.IsPreRelease() {
			p.FoundVersion.ParsedVersion = v.String()
			p.FoundVersion.OriginalVersion = v.Original()
			return nil
		}
	}

	for _, v := range p.versions {
		if specifiers.Check(v) {
			p.FoundVersion.ParsedVersion = v.String()
			p.FoundVersion.OriginalVersion = v.Original()
			return nil
		}
	}

	return ErrNoVersionFound
}

// boundPEP440Pattern returns pattern without any version lower than lowerBound, each group
// of an "||" pattern getting its own bound. "*" becomes the bound alone.
//
// A specifier can't name a local version, so "2.1.0+cpu" is bounded at "2.1.0". A pre-release
// lowerBound, such as "2.0b1", bounds a group at itself: in a PEP 440 specifier, naming a
// pre-release makes every pre-release match, so a package only published as pre-releases keeps
// finding the one in use and newer ones. Search still prefers a matching stable version.
//
// It returns an error when lowerBound isn't a PEP 440 version or pattern isn't a valid
// PEP 440 specifier, as a pattern then can't be bounded.
func boundPEP440Pattern(pattern, lowerBound string) (string, error) {
	v, err := pep440.Parse(lowerBound)
	if err != nil {
		return "", fmt.Errorf("%q is not a PEP 440 version: %w", lowerBound, err)
	}

	bound := ">=" + v.Public()

	pattern = strings.TrimSpace(pattern)
	if pattern == "" || pattern == "*" {
		return bound, nil
	}

	if _, err := pep440.NewSpecifiers(pattern); err != nil {
		return "", fmt.Errorf("%q is not a PEP 440 specifier: %w", pattern, err)
	}

	groups := strings.Split(pattern, "||")
	for i, group := range groups {
		groups[i] = bound + ", " + strings.TrimSpace(group)
	}
	bounded := strings.Join(groups, " || ")

	if _, err := pep440.NewSpecifiers(bounded); err != nil {
		return "", fmt.Errorf("bounding %q at %q: %w", pattern, lowerBound, err)
	}
	return bounded, nil
}
