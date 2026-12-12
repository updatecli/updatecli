package client

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	// A developer's AWS_PROFILE naming a missing profile would fail LoadDefaultConfig.
	empty := filepath.Join(t.TempDir(), "none")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_CONFIG_FILE", empty)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", empty)

	t.Run("defaults region and keeps endpoint unset", func(t *testing.T) {
		t.Setenv("AWS_IGNORE_CONFIGURED_ENDPOINT_URLS", "true")

		cfg, err := LoadConfig(context.Background(), Spec{})
		require.NoError(t, err)
		assert.Equal(t, DefaultRegion, cfg.Region)
		assert.Nil(t, cfg.BaseEndpoint)
	})

	t.Run("applies region, endpoint and static credentials", func(t *testing.T) {
		cfg, err := LoadConfig(context.Background(), Spec{
			Region:    "eu-west-1",
			Endpoint:  "http://localhost:4566",
			AccessKey: "AK",
			SecretKey: "SK",
		})
		require.NoError(t, err)
		assert.Equal(t, "eu-west-1", cfg.Region)
		assert.Equal(t, aws.String("http://localhost:4566"), cfg.BaseEndpoint)

		creds, err := cfg.Credentials.Retrieve(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "AK", creds.AccessKeyID)
		assert.Equal(t, "SK", creds.SecretAccessKey)
	})
}
