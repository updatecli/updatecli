package tag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/updatecli/updatecli/pkg/core/result"
)

func TestChangelog(t *testing.T) {
	const compareURL = "https://example.test/stash/projects/updatecli/repos/updatecli/compare/commits?sourceBranch=refs%2Ftags%2Frelease%2Fv1.1.0&targetBranch=refs%2Ftags%2Fv1.0.0"
	const tagURL = "https://example.test/stash/projects/updatecli/repos/updatecli/browse?at=refs%2Ftags%2Fv1.1.0"

	tests := []struct {
		name string
		url  string
		from string
		to   string
		want *result.Changelogs
	}{
		{
			name: "tags with a slash use the comparison page",
			url:  "https://example.test/stash",
			from: "v1.0.0",
			to:   "release/v1.1.0",
			want: &result.Changelogs{{
				Title: "release/v1.1.0",
				Body:  `No release notes found for tag "release/v1.1.0", see ` + compareURL,
				URL:   compareURL,
			}},
		},
		{
			name: "a single tag uses its browse page",
			url:  "https://example.test/stash/",
			to:   "v1.1.0",
			want: &result.Changelogs{{
				Title: "v1.1.0",
				Body:  `No release notes found for tag "v1.1.0", see ` + tagURL,
				URL:   tagURL,
			}},
		},
		{
			name: "identical versions use the tag page",
			url:  "https://example.test/stash",
			from: "v1.1.0",
			to:   "v1.1.0",
			want: &result.Changelogs{{
				Title: "v1.1.0",
				Body:  `No release notes found for tag "v1.1.0", see ` + tagURL,
				URL:   tagURL,
			}},
		},
		{
			name: "credentials query and fragment are removed",
			url:  "https://user:secret@example.test/stash/?view=1#top",
			from: "v1.0.0",
			to:   "release/v1.1.0",
			want: &result.Changelogs{{
				Title: "release/v1.1.0",
				Body:  `No release notes found for tag "release/v1.1.0", see ` + compareURL,
				URL:   compareURL,
			}},
		},
		{
			name: "an empty target has no changelog",
			url:  "https://example.test/stash",
			from: "v1.0.0",
		},
		{
			name: "an invalid server URL has no changelog",
			url:  "://example.test",
			to:   "v1.1.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := Stash{spec: Spec{Owner: "updatecli", Repository: "updatecli"}}
			g.spec.URL = tt.url

			assert.Equal(t, tt.want, g.Changelog(tt.from, tt.to))
		})
	}
}
