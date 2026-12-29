package client

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

// LoadConfig returns an AWS configuration built from the spec, falling back to
// the default AWS credential chain when no static credentials are set.
//
// The region is the spec one when set, otherwise the one resolved by the default
// AWS configuration (AWS_REGION, shared profile), otherwise DefaultRegion.
func LoadConfig(ctx context.Context, s Spec) (aws.Config, error) {
	configOptions := []func(*config.LoadOptions) error{
		config.WithRetryMaxAttempts(3),
	}

	if s.Region != "" {
		configOptions = append(configOptions, config.WithRegion(s.Region))
	}

	if s.AccessKey != "" && s.SecretKey != "" {
		configOptions = append(configOptions, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(s.AccessKey, s.SecretKey, ""),
		))
	}

	cfg, err := config.LoadDefaultConfig(ctx, configOptions...)
	if err != nil {
		return aws.Config{}, fmt.Errorf("loading AWS config: %w", err)
	}

	if cfg.Region == "" {
		cfg.Region = DefaultRegion
	}

	if s.Endpoint != "" {
		cfg.BaseEndpoint = aws.String(s.Endpoint)
	}

	return cfg, nil
}
