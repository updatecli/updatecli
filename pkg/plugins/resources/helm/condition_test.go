package helm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

func TestCondition(t *testing.T) {
	tests := []struct {
		name                 string
		chart                Spec
		expected             bool
		expectedError        bool
		expectedErrorMessage error
	}{
		{
			chart: Spec{
				URL:     "https://charts.jenkins.io",
				Name:    "jenkins",
				Version: "2.19.0",
			},
			expected: true,
		},
		{
			chart: Spec{
				URL:     "https://kubernetes-charts.storage.googleapis.com",
				Name:    "jenkins",
				Version: "999",
			},
			expectedError:        true,
			expectedErrorMessage: errors.New(`helm repository returned HTTP 403 for "https://kubernetes-charts.storage.googleapis.com/index.yaml"`),
		},
		{
			chart: Spec{
				URL:     "https://charts.jenkins.io",
				Name:    "jenkins",
				Version: "999",
			},
			expected: false,
		},
		// Disabling the test for now as the GitHub Action doesn't have credentials nor allowed to anonymously query the ghcr.io API
		//{
		//	name: "Successful OCI result v1",
		//	chart: Spec{
		//		URL:     "oci://ghcr.io/olblak/charts/",
		//		Name:    "upgrade-responder",
		//		Version: "v0.1.5",
		//	},
		//	expected: true,
		//},
		//{
		//	name: "Not found OCI result",
		//	chart: Spec{
		//		URL:     "oci://ghcr.io/olblak/charts/",
		//		Name:    "upgrade-responder",
		//		Version: "v9.9.9",
		//	},
		//	expected:             false,
		//},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(tt.chart)
			require.NoError(t, err)

			gotResult, _, gotErr := got.Condition(context.Background(), "", nil, pathresolver.Resolver{})

			switch tt.expectedError {
			case true:
				if assert.Error(t, gotErr) {
					assert.Equal(t, tt.expectedErrorMessage.Error(), gotErr.Error())
				}
				return
			case false:
				require.NoError(t, gotErr)
			}
			assert.Equal(t, tt.expected, gotResult)
		})
	}
}

func TestConditionHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	url := strings.Replace(server.URL, "://", "://user:secret@", 1)
	got, err := New(Spec{URL: url, Name: "mychart", Version: "1.0.0"})
	require.NoError(t, err)

	_, _, err = got.Condition(context.Background(), "", nil, pathresolver.Resolver{})
	// The credentials of the repository URL must not be in the error.
	redacted := strings.Replace(server.URL, "://", "://****:****@", 1)
	assert.EqualError(t, err, `helm repository returned HTTP 401 for "`+redacted+`/index.yaml"`)
}
