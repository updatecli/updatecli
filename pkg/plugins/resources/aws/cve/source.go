package cve

import (
	"context"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// Source returns the aggregate status or release metadata for a fixed CVE.
func (c *CVE) Source(ctx context.Context, _ pathresolver.Resolver, res *result.Source) error {
	info, err := c.lookup(ctx, c.Spec.CVE)
	if err != nil {
		return err
	}
	value := info.status()
	if c.Spec.Output != outputStatus && value != fixed {
		return fmt.Errorf("%s on %s is %s, cannot return %s", c.Spec.CVE, c.Spec.Product, value, c.Spec.Output)
	}
	switch c.Spec.Output {
	case outputReleaseDate:
		value = info.releaseDate
	case outputAdvisory, outputAdvisoryURL:
		if len(info.advisories) != 1 {
			return fmt.Errorf("expected one advisory for %s, found %d", c.Spec.CVE, len(info.advisories))
		}
		for _, a := range info.advisories {
			value = a.ID
			if c.Spec.Output == outputAdvisoryURL {
				value = a.URL
			}
		}
	}
	res.Result = result.SUCCESS
	res.Information = value
	res.Description = fmt.Sprintf("%s on %s: %s is %s", c.Spec.CVE, c.Spec.Product, c.Spec.Output, value)
	return nil
}
