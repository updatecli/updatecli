package client

import "testing"

func TestValidateEndpointDelimiters(t *testing.T) {
	for _, suffix := range []string{"?", "#", "?query", "#fragment"} {
		if err := ValidateEndpoint("https://example.test/api" + suffix); err == nil {
			t.Errorf("accepted endpoint with delimiter %q", suffix)
		}
	}
	if err := ValidateEndpoint("https://example.test/api%3F%23"); err != nil {
		t.Errorf("encoded path characters are valid: %v", err)
	}
}
