package registry

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/httpclient"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestCondition(t *testing.T) {
	tests := []struct {
		name             string
		spec             Spec
		source           string
		expectedResult   bool
		expectedError    bool
		expectedErrorMsg error
		expectedUrl      string
		mockedHttpBody   string
		mockedHttpError  error
	}{
		{
			name: "Success - provider",
			spec: Spec{
				Type:      "provider",
				Namespace: "hashicorp",
				Name:      "kubernetes",
				Version:   "2.23.0",
			},
			expectedResult: true,
			expectedUrl:    "https://registry.terraform.io/v1/providers/hashicorp/kubernetes/versions",
			mockedHttpBody: `{ "versions" : [{ "version": "2.23.0" }] }`,
		},
		{
			name: "Success - module",
			spec: Spec{
				Type:         "module",
				Namespace:    "terraform-aws-modules",
				Name:         "vpc",
				TargetSystem: "aws",
				Version:      "5.1.1",
			},
			expectedResult: true,
			expectedUrl:    "https://registry.terraform.io/v1/modules/terraform-aws-modules/vpc/aws/versions",
			mockedHttpBody: `{ "modules": [{ "versions" : [{ "version": "5.1.1" }] }] }`,
		},
		{
			name: "Success - provider source",
			spec: Spec{
				Type:      "provider",
				Namespace: "hashicorp",
				Name:      "kubernetes",
			},
			source:         "2.23.0",
			expectedResult: true,
			expectedUrl:    "https://registry.terraform.io/v1/providers/hashicorp/kubernetes/versions",
			mockedHttpBody: `{ "versions" : [{ "version": "2.23.0" }] }`,
		},
		{
			name: "Success - module source",
			spec: Spec{
				Type:         "module",
				Namespace:    "terraform-aws-modules",
				Name:         "vpc",
				TargetSystem: "aws",
			},
			source:         "5.1.1",
			expectedResult: true,
			expectedUrl:    "https://registry.terraform.io/v1/modules/terraform-aws-modules/vpc/aws/versions",
			mockedHttpBody: `{ "modules": [{ "versions" : [{ "version": "5.1.1" }] }] }`,
		},
		{
			name: "Failed - missing version",
			spec: Spec{
				Type:      "provider",
				Namespace: "hashicorp",
				Name:      "kubernetes",
				Version:   "2.22.1111",
			},
			expectedResult: false,
			expectedUrl:    "https://registry.terraform.io/v1/providers/hashicorp/kubernetes/versions",
			mockedHttpBody: `{ "versions" : [{ "version": "2.23.0" }] }`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.spec.Validate()
			require.NoError(t, err)

			got, err := New(tt.spec)
			require.NoError(t, err)

			got.webClient = &httpclient.MockClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					assert.Equal(t, tt.expectedUrl, req.URL.String())
					body := tt.mockedHttpBody
					statusCode := 200
					return &http.Response{
						StatusCode: statusCode,
						Body:       io.NopCloser(strings.NewReader(body)),
					}, tt.mockedHttpError
				},
			}

			gotResult, _, gotErr := got.Condition(context.Background(), tt.source, nil, pathresolver.Resolver{})
			if tt.expectedError {
				if assert.Error(t, gotErr) {
					assert.Equal(t, tt.expectedErrorMsg.Error(), gotErr.Error())
				}
				return
			}
			require.NoError(t, gotErr)
			assert.Equal(t, tt.expectedResult, gotResult)
		})
	}
}

func TestConditionHTTPError(t *testing.T) {
	tests := []struct {
		status        int
		expectedError string
	}{
		{status: http.StatusUnauthorized, expectedError: "terraform registry returned HTTP 401"},
		{status: http.StatusInternalServerError, expectedError: "terraform registry returned HTTP 500"},
		// A missing provider only leaves the condition unmet.
		{status: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			// The resource is built without New, which runs the service discovery against the live registry.
			webClient := &httpclient.MockClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					if req.URL.Path == "/.well-known/terraform.json" {
						return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"providers.v1":"/v1/providers/"}`))}, nil
					}
					return &http.Response{StatusCode: tt.status, Body: http.NoBody}, nil
				},
			}
			spec := Spec{Type: "provider", Namespace: "hashicorp", Name: "kubernetes", Version: "2.23.0"}
			address, err := newRegistryAddress(context.Background(), webClient, spec)
			require.NoError(t, err)
			got := &TerraformRegistry{Spec: spec, webClient: webClient, registryAddress: address}

			pass, _, err := got.Condition(context.Background(), "", nil, pathresolver.Resolver{})
			assert.False(t, pass)
			if tt.expectedError == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.expectedError)
		})
	}
}
