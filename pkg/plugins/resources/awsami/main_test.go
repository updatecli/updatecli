package awsami

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewRegion(t *testing.T) {
	tests := []struct {
		name             string
		spec             Spec
		awsRegion        string
		awsDefaultRegion string
		expectedRegion   string
	}{
		{
			name:           "spec region wins over the environment",
			spec:           Spec{Region: "eu-west-1"},
			awsRegion:      "eu-central-1",
			expectedRegion: "eu-west-1",
		},
		{
			name:           "AWS_REGION is used when the spec sets no region",
			awsRegion:      "eu-central-1",
			expectedRegion: "eu-central-1",
		},
		{
			name:             "AWS_DEFAULT_REGION is used when AWS_REGION is unset",
			awsDefaultRegion: "ap-southeast-2",
			expectedRegion:   "ap-southeast-2",
		},
		{
			name:           "us-east-1 is used when nothing sets a region",
			expectedRegion: defaultRegion,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Isolate the test from any AWS configuration on the machine.
			missing := filepath.Join(t.TempDir(), "missing")
			t.Setenv("AWS_CONFIG_FILE", missing)
			t.Setenv("AWS_SHARED_CREDENTIALS_FILE", missing)
			t.Setenv("AWS_PROFILE", "")
			t.Setenv("AWS_REGION", tt.awsRegion)
			t.Setenv("AWS_DEFAULT_REGION", tt.awsDefaultRegion)

			ami, err := New(tt.spec)
			require.NoError(t, err)

			assert.Equal(t, tt.expectedRegion, ami.queriedRegion())
			assert.Equal(t, tt.spec.Region, ami.Spec.Region, "the spec must keep the region as written")
		})
	}
}
