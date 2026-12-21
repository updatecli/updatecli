// Package cve queries Amazon Linux Security Center package and advisory data.
package cve

import (
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/core/result"
)

// CVE checks Amazon Linux fix availability without AWS credentials.
type CVE struct {
	Spec   Spec
	client httpclient.HTTPClient
}

// New decodes and validates an aws/cve resource.
func New(spec any) (*CVE, error) {
	var s Spec
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{Result: &s, ErrorUnused: true})
	if err != nil {
		return nil, err
	}
	if err := decoder.Decode(spec); err != nil {
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &CVE{Spec: s, client: httpclient.NewThrottledRetryClient(time.Second, 1)}, nil
}

// Changelog is unsupported.
func (c *CVE) Changelog(from, to string) *result.Changelogs { return nil }

// ReportConfig identifies the public CVE query.
func (c *CVE) ReportConfig() any { return c.Spec }
