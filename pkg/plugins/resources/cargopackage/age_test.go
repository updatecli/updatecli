package cargopackage

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/utils/age"
	"github.com/updatecli/updatecli/pkg/plugins/utils/cargo"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

const (
	mockedRegistryURL = "https://crates.io/api/v1/crates"

	// packageDataWithoutDates is a crates.io API response listing 1.0.0 and 1.1.0, without
	// any release date.
	packageDataWithoutDates = `{
  "crate": {"name": "crate-test"},
  "versions": [
    {"num": "1.1.0", "yanked": false},
    {"num": "1.0.0", "yanked": false}
  ]
}`
)

// packageDataWithDates returns a crates.io API response listing 1.0.0, released 30 days ago,
// 1.1.0, released 10 days ago, 1.2.0, released 2 days ago, and 1.3.0 released 2 days ago but yanked.
func packageDataWithDates() string {
	daysAgo := func(days int) string {
		return time.Now().Add(-time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339Nano)
	}

	return fmt.Sprintf(`{
  "crate": {"name": "crate-test"},
  "versions": [
    {"num": "1.3.0", "yanked": true, "created_at": %q},
    {"num": "1.2.0", "yanked": false, "created_at": %q},
    {"num": "1.1.0", "yanked": false, "created_at": %q},
    {"num": "1.0.0", "yanked": false, "created_at": %q}
  ]
}`, daysAgo(2), daysAgo(2), daysAgo(10), daysAgo(30))
}

// packageDataPartiallyDated returns a crates.io API response listing 1.0.0, released 30 days ago,
// and 2.0.0 without a release date.
func packageDataPartiallyDated() string {
	return fmt.Sprintf(`{
  "crate": {"name": "crate-test"},
  "versions": [
    {"num": "2.0.0", "yanked": false},
    {"num": "1.0.0", "yanked": false, "created_at": %q}
  ]
}`, time.Now().Add(-30*24*time.Hour).UTC().Format(time.RFC3339Nano))
}

func newMockedCargoPackage(t *testing.T, spec Spec, body string) *CargoPackage {
	t.Helper()

	spec.Registry = cargo.Registry{
		URL: mockedRegistryURL,
		Auth: cargo.InlineKeyChain{
			Token:        "mytoken",
			HeaderFormat: "Bearer %s",
		},
	}

	cp, err := New(spec, false)
	require.NoError(t, err)
	cp.webClient = GetMockClient(mockedRegistryURL, "mytoken", body, 200, "Bearer %s")

	return cp
}

func TestSourceAge(t *testing.T) {
	tests := []struct {
		name           string
		spec           Spec
		body           string
		expectedResult string
		expectedStatus string
		expectedError  bool
	}{
		{
			name: "without age filter, the latest version is returned",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: "*"},
			},
			body:           packageDataWithDates(),
			expectedResult: "1.2.0",
			expectedStatus: result.SUCCESS,
		},
		{
			name: "a minimum age skips the versions still cooling down",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: "*"},
				Age:           age.Spec{Minimum: "7d"},
			},
			body:           packageDataWithDates(),
			expectedResult: "1.1.0",
			expectedStatus: result.SUCCESS,
		},
		{
			name: "a minimum age also applies to the latest kind",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "latest"},
				Age:           age.Spec{Minimum: "7d"},
			},
			body:           packageDataWithDates(),
			expectedResult: "1.1.0",
			expectedStatus: result.SUCCESS,
		},
		{
			name: "a maximum age discards the versions too old",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: "<1.2.0"},
				Age:           age.Spec{Maximum: "20d"},
			},
			body:           packageDataWithDates(),
			expectedResult: "1.1.0",
			expectedStatus: result.SUCCESS,
		},
		{
			name: "the source is skipped while every matching version is cooling down",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: ">=1.2.0"},
				Age:           age.Spec{Minimum: "7d"},
			},
			body:           packageDataWithDates(),
			expectedStatus: result.SKIPPED,
		},
		{
			name: "the source is skipped when every version is cooling down",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: "*"},
				Age:           age.Spec{Minimum: "60d"},
			},
			body:           packageDataWithDates(),
			expectedStatus: result.SKIPPED,
		},
		{
			name: "the source is skipped when the registry reports no release date",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: "*"},
				Age:           age.Spec{Minimum: "7d"},
			},
			body:           packageDataWithoutDates,
			expectedStatus: result.SKIPPED,
		},
		{
			// 1.0.0 passes the age filter, so an undated 2.0.0 is a registry gap rather than an
			// age hold, as for the npm, PyPI and Go module sources
			name: "a version filter matching only undated versions fails while another passes the age filter",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: ">=2.0.0"},
				Age:           age.Spec{Minimum: "7d"},
			},
			body:          packageDataPartiallyDated(),
			expectedError: true,
		},
		{
			name: "a version filter matching only undated versions skips while none passes the age filter",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: ">=2.0.0"},
				Age:           age.Spec{Minimum: "60d"},
			},
			body:           packageDataPartiallyDated(),
			expectedStatus: result.SKIPPED,
		},
		{
			name: "a version filter matching no version still fails",
			spec: Spec{
				Package:       "crate-test",
				VersionFilter: version.Filter{Kind: "semver", Pattern: ">=2.0.0"},
				Age:           age.Spec{Minimum: "7d"},
			},
			body:          packageDataWithDates(),
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cp := newMockedCargoPackage(t, tt.spec, tt.body)

			gotResult := result.Source{}
			err := cp.Source(context.Background(), pathresolver.Resolver{}, &gotResult)
			if tt.expectedError {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, gotResult.Result)
			assert.Equal(t, tt.expectedResult, gotResult.Information)
		})
	}
}

func TestSourceLatestSortsSemantically(t *testing.T) {
	daysAgo := func(days int) string {
		return time.Now().Add(-time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339Nano)
	}
	body := fmt.Sprintf(`{
  "crate": {"name": "crate-test"},
  "versions": [
    {"num": "0.10.0", "yanked": false, "created_at": %q},
    {"num": "0.9.0", "yanked": false, "created_at": %q}
  ]
}`, daysAgo(10), daysAgo(30))

	for _, releaseAge := range []age.Spec{{}, {Minimum: "7d"}} {
		cp := newMockedCargoPackage(t, Spec{Package: "crate-test", Age: releaseAge}, body)

		gotResult := result.Source{}
		require.NoError(t, cp.Source(context.Background(), pathresolver.Resolver{}, &gotResult))
		assert.Equal(t, "0.10.0", gotResult.Information, "age %+v", releaseAge)
	}
}

func TestSourceAgeWithRegistryIndex(t *testing.T) {
	dir, err := CreateDummyIndex()
	require.NoError(t, err)
	defer os.RemoveAll(dir)

	cp, err := New(Spec{
		Registry: cargo.Registry{RootDir: dir},
		Package:  "crate-test",
		Age:      age.Spec{Minimum: "7d"},
	}, false)
	require.NoError(t, err)

	gotResult := result.Source{}
	require.NoError(t, cp.Source(context.Background(), pathresolver.Resolver{}, &gotResult))
	assert.Equal(t, result.SKIPPED, gotResult.Result)
	// Waiting won't help, so the description mustn't say "yet"
	assert.Contains(t, gotResult.Description, "no release date")
	assert.NotContains(t, gotResult.Description, "yet")
}

func TestSourceAgeCoolingDownDescription(t *testing.T) {
	cp := newMockedCargoPackage(t, Spec{Package: "crate-test", Age: age.Spec{Minimum: "60d"}}, packageDataWithDates())

	gotResult := result.Source{}
	require.NoError(t, cp.Source(context.Background(), pathresolver.Resolver{}, &gotResult))
	assert.Equal(t, result.SKIPPED, gotResult.Result)
	assert.Contains(t, gotResult.Description, "matches the age filter yet")
}

func TestConditionAge(t *testing.T) {
	tests := []struct {
		name            string
		version         string
		body            string
		expected        bool
		expectedMessage string
	}{
		{
			name:            "a version old enough passes",
			version:         "1.1.0",
			body:            packageDataWithDates(),
			expected:        true,
			expectedMessage: "matching the age filter",
		},
		{
			name:            "a version still cooling down fails without being reported missing",
			version:         "1.2.0",
			body:            packageDataWithDates(),
			expectedMessage: "doesn't match the age filter",
		},
		{
			name:            "a registry reporting no release date fails without error",
			version:         "1.1.0",
			body:            packageDataWithoutDates,
			expectedMessage: "no release date",
		},
		{
			name:            "a yanked version doesn't exist",
			version:         "1.3.0",
			body:            packageDataWithDates(),
			expectedMessage: "doesn't exist",
		},
		{
			name:            "a version never published doesn't exist",
			version:         "9.9.9",
			body:            packageDataWithDates(),
			expectedMessage: "doesn't exist",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cp := newMockedCargoPackage(t, Spec{
				Package: "crate-test",
				Version: tt.version,
				Age:     age.Spec{Minimum: "7d"},
			}, tt.body)

			pass, message, err := cp.Condition(context.Background(), "", nil, pathresolver.Resolver{})
			require.NoError(t, err)
			assert.Equal(t, tt.expected, pass)
			assert.Contains(t, message, tt.expectedMessage)
		})
	}
}

func TestConditionAgeWithRegistryIndex(t *testing.T) {
	dir, err := CreateDummyIndex()
	require.NoError(t, err)
	defer os.RemoveAll(dir)

	cp, err := New(Spec{
		Registry: cargo.Registry{RootDir: dir},
		Package:  "crate-test",
		Version:  "0.1.0",
		Age:      age.Spec{Minimum: "7d"},
	}, false)
	require.NoError(t, err)

	pass, message, err := cp.Condition(context.Background(), "", nil, pathresolver.Resolver{})
	require.NoError(t, err)
	assert.False(t, pass)
	assert.Contains(t, message, "no release date")
}

func TestNewInvalidAge(t *testing.T) {
	_, err := New(Spec{Package: "crate-test", Age: age.Spec{Minimum: "seven days"}}, false)
	assert.Error(t, err)
}
