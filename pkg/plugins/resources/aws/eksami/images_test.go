package eksami

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSSMAPI returns a fixed single page of parameters.
type fakeSSMAPI struct {
	parameters []types.Parameter
}

func (f fakeSSMAPI) GetParametersByPath(context.Context, *ssm.GetParametersByPathInput, ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	return &ssm.GetParametersByPathOutput{Parameters: f.parameters}, nil
}

func (f fakeSSMAPI) GetParameter(context.Context, *ssm.GetParameterInput, ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	return nil, &types.ParameterNotFound{}
}

// loopingSSMAPI returns the same parameter and the same NextToken on every page.
// It errors after a few calls, so a missing duplicate token guard fails the
// test rather than hanging it.
type loopingSSMAPI struct {
	fakeSSMAPI
	calls *int
}

func (f loopingSSMAPI) GetParametersByPath(context.Context, *ssm.GetParametersByPathInput, ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	*f.calls++
	if *f.calls > 5 {
		return nil, errors.New("pagination did not stop on a repeated token")
	}
	return &ssm.GetParametersByPathOutput{Parameters: f.parameters, NextToken: aws.String("same")}, nil
}

func parameter(name, value string) types.Parameter {
	return types.Parameter{Name: aws.String(name), Value: aws.String(value)}
}

func TestImagesSkipsParametersThatAreNotAMIs(t *testing.T) {
	tests := []struct {
		name       string
		parameters []types.Parameter
		wantIDs    []string
		wantErr    string
	}{
		{
			name: "invalid entries are skipped",
			parameters: []types.Parameter{
				parameter("not-json", "plain text"),
				parameter("v20261204", `{"image_id":"ami-0123456789abcdef0","release_version":"1.35.11-20261204"}`),
				parameter("no-image-id", `{"release_version":"1.35.10-20261120"}`),
			},
			wantIDs: []string{"ami-0123456789abcdef0"},
		},
		{
			name: "no valid entry left",
			parameters: []types.Parameter{
				parameter("not-json", "plain text"),
				parameter("no-image-id", `{}`),
			},
			wantErr: "no EKS optimized AMI found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := New(map[string]any{"kubernetesversion": "1.35"})
			require.NoError(t, err)
			e.apiClient = fakeSSMAPI{parameters: tt.parameters}

			got, err := e.images(context.Background())
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)

			var ids []string
			for _, img := range got {
				ids = append(ids, img.ImageID)
			}
			assert.Equal(t, tt.wantIDs, ids)
		})
	}
}

func TestImagesStopsOnDuplicateToken(t *testing.T) {
	e, err := New(map[string]any{"kubernetesversion": "1.35"})
	require.NoError(t, err)

	calls := 0
	e.apiClient = loopingSSMAPI{
		fakeSSMAPI: fakeSSMAPI{parameters: []types.Parameter{
			parameter("v20261204", `{"image_id":"ami-0123456789abcdef0","release_version":"1.35.11-20261204"}`),
		}},
		calls: &calls,
	}

	got, err := e.images(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, 2)
	assert.Equal(t, 2, calls)
}
