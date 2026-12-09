package helm

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// TestSource is an integration tests that test that retrieving source value effectively works
func TestSource(t *testing.T) {

	tests := []struct {
		name                 string
		chart                Spec
		expected             string
		expectedError        bool
		expectedErrorMessage error
	}{
		{
			name: "Successful result",
			chart: Spec{
				URL:  "https://stenic.github.io/helm-charts",
				Name: "proxy",
			},
			expected: "1.0.3",
		},
		{
			name: "Chart not found",
			chart: Spec{
				URL:  "https://charts.jetstack.io",
				Name: "tor-prox",
			},
			expectedError:        true,
			expectedErrorMessage: errors.New("helm chart \"tor-prox\" not found from Helm Chart repository \"https://example.com/index.yaml\""),
		},
		{
			name: "Registry not found",
			chart: Spec{
				URL:     "https://example.com",
				Name:    "jenkins",
				Version: "999",
			},
			expected:             "",
			expectedError:        true,
			expectedErrorMessage: errors.New("something went wrong while contacting \"https://example.com/index.yaml\""),
		},
		// Disabling the test for now as the GitHub Action doesn't have credentials nor allowed to anonymously query the ghcr.io API
		//{
		//	name: "Successful OCI result",
		//	chart: Spec{
		//		URL:  "oci://ghcr.io/olblak/charts/",
		//		Name: "upgrade-responder",
		//		VersionFilter: version.Filter{
		//			Kind:    "semver",
		//			Pattern: "v0.1.5",
		//		},
		//	},
		//	expected: "v0.1.5",
		//},
		//{
		//	name: "Successful OCI result using semver version filter",
		//	chart: Spec{
		//		URL:  "oci://ghcr.io/olblak/charts",
		//		Name: "upgrade-responder",
		//		VersionFilter: version.Filter{
		//			Kind:    "semver",
		//			Pattern: "v0.1.5",
		//		},
		//	},
		//	expected: "v0.1.5",
		//},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(tt.chart)
			require.NoError(t, err)

			gotResult := result.Source{}
			err = got.Source(context.Background(), pathresolver.Resolver{}, &gotResult)

			switch tt.expectedError {
			case true:
				assert.Error(t, err)
			case false:
				require.NoError(t, err)
			}
			assert.Equal(t, tt.expected, gotResult.Information)
		})
	}
}

func TestSourceAge(t *testing.T) {
	// testdata/age holds 1.0.0 created long ago, 1.1.0 created in the future, so always
	// too recent for a minimum age, and 1.2.0 without a creation date.
	tests := []struct {
		name           string
		age            age.Spec
		filter         version.Filter
		expected       string
		expectedResult string
		expectedError  bool
	}{
		{
			name:           "no age filter keeps every version",
			expected:       "1.2.0",
			expectedResult: result.SUCCESS,
		},
		{
			name:           "minimum age skips recent and undated versions",
			age:            age.Spec{Minimum: "7d"},
			expected:       "1.0.0",
			expectedResult: result.SUCCESS,
		},
		{
			name:           "every matching version still cooling down",
			age:            age.Spec{Minimum: "7d"},
			filter:         version.Filter{Kind: "semver", Pattern: "~1.1"},
			expectedResult: result.SKIPPED,
		},
		{
			name:          "only an undated version matches while another passes the age filter",
			age:           age.Spec{Minimum: "7d"},
			filter:        version.Filter{Kind: "semver", Pattern: ">=1.2.0"},
			expectedError: true,
		},
		{
			name:           "only an undated version matches and no version passes the age filter",
			age:            age.Spec{Minimum: "36500d"},
			filter:         version.Filter{Kind: "semver", Pattern: ">=1.2.0"},
			expectedResult: result.SKIPPED,
		},
		{
			name:          "no version matching the filter at all",
			age:           age.Spec{Minimum: "7d"},
			filter:        version.Filter{Kind: "semver", Pattern: ">=2.0.0"},
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(Spec{
				URL:           "testdata/age",
				Name:          "app",
				Age:           tt.age,
				VersionFilter: tt.filter,
			})
			require.NoError(t, err)

			gotResult := result.Source{}
			err = got.Source(context.Background(), pathresolver.Resolver{}, &gotResult)
			if tt.expectedError {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedResult, gotResult.Result)
			assert.Equal(t, tt.expected, gotResult.Information)
		})
	}
}

func TestNewAge(t *testing.T) {
	_, err := New(Spec{URL: "oci://ghcr.io/example/charts", Name: "app", Age: age.Spec{Minimum: "7d"}})
	assert.ErrorIs(t, err, ErrWrongConfig)

	_, err = New(Spec{URL: "https://example.com", Name: "app", Age: age.Spec{Minimum: "seven days"}})
	assert.Error(t, err)

	_, err = New(Spec{URL: "https://example.com", Name: "app", Age: age.Spec{Minimum: "7d"}})
	assert.NoError(t, err)
}
