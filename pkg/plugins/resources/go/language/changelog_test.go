package language

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/result"
)

func TestChangelog(t *testing.T) {
	tests := []struct {
		name           string
		from           string
		to             string
		expectedResult *result.Changelogs
	}{
		{
			name: "Test new minor version",
			from: "1.20",
			to:   "1.20",
			expectedResult: &result.Changelogs{
				{
					Title: "1.20",
					Body:  "Golang changelog for version \"1.20\" is available on \"https://go.dev/doc/go1.20\"",
					URL:   "https://go.dev/doc/go1.20",
				},
			},
		},
		{
			name: "Test new patch version",
			from: "1.20.1",
			to:   "1.20.1",
			expectedResult: &result.Changelogs{
				{
					Title: "1.20.1",
					Body:  "Golang changelog for version \"1.20.1\" is available on \"https://go.dev/doc/devel/release#go1.20.minor\"",
					URL:   "https://go.dev/doc/devel/release#go1.20.minor",
				},
			},
		},
		{
			name:           "Test without input",
			expectedResult: nil,
		},
	}

	language, err := New(Spec{})
	require.NoError(t, err)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotResult := language.Changelog(tt.from, tt.to)
			assert.Equal(t, tt.expectedResult, gotResult)
		})
	}
}

type fakeGoDevClient struct {
	body string
}

func (f fakeGoDevClient) Do(_ *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func (f fakeGoDevClient) Get(_ string) (*http.Response, error) {
	return f.Do(nil)
}

func TestChangelogRange(t *testing.T) {
	body := `[
		{"version": "go1.22rc1", "stable": false},
		{"version": "go1.21.0", "stable": true},
		{"version": "go1.21.1", "stable": true},
		{"version": "go1.21.2", "stable": true},
		{"version": "go1.22.0", "stable": true},
		{"version": "go1.22.1", "stable": true},
		{"version": "go1.22.2", "stable": true}
	]`

	language, err := New(Spec{})
	require.NoError(t, err)
	language.webClient = fakeGoDevClient{body: body}

	gotResult := language.Changelog("1.21.1", "1.22.1")
	assert.Equal(t, &result.Changelogs{
		{
			Title: "1.21.2",
			Body:  "Golang changelog for version \"1.21.2\" is available on \"https://go.dev/doc/devel/release#go1.21.minor\"",
			URL:   "https://go.dev/doc/devel/release#go1.21.minor",
		},
		{
			Title: "1.22",
			Body:  "Golang changelog for version \"1.22\" is available on \"https://go.dev/doc/go1.22\"",
			URL:   "https://go.dev/doc/go1.22",
		},
		{
			Title: "1.22.1",
			Body:  "Golang changelog for version \"1.22.1\" is available on \"https://go.dev/doc/devel/release#go1.22.minor\"",
			URL:   "https://go.dev/doc/devel/release#go1.22.minor",
		},
	}, gotResult)

	// A target that go.dev doesn't list yet is still included
	gotResult = language.Changelog("1.22.1", "1.22.3")
	assert.Equal(t, &result.Changelogs{
		{
			Title: "1.22.2",
			Body:  "Golang changelog for version \"1.22.2\" is available on \"https://go.dev/doc/devel/release#go1.22.minor\"",
			URL:   "https://go.dev/doc/devel/release#go1.22.minor",
		},
		{
			Title: "1.22.3",
			Body:  "Golang changelog for version \"1.22.3\" is available on \"https://go.dev/doc/devel/release#go1.22.minor\"",
			URL:   "https://go.dev/doc/devel/release#go1.22.minor",
		},
	}, gotResult)

	// Without a usable range, only the target version is returned
	gotResult = language.Changelog("1.23.0", "1.22.1")
	assert.Equal(t, &result.Changelogs{
		{
			Title: "1.22.1",
			Body:  "Golang changelog for version \"1.22.1\" is available on \"https://go.dev/doc/devel/release#go1.22.minor\"",
			URL:   "https://go.dev/doc/devel/release#go1.22.minor",
		},
	}, gotResult)
}
