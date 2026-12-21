package changelog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

// TestSelectReleasesDefaultKind covers the detection of semantic versions when
// no version filter is set, on tags listed in publication order.
func TestSelectReleasesDefaultKind(t *testing.T) {
	tests := []struct {
		name      string
		published []string
		from      string
		to        string
		want      []string
	}{
		{
			name:      "partial versions are compared as semver",
			published: []string{"v1.9", "v1.10", "v1.8"},
			from:      "v1.8",
			to:        "v1.10",
			want:      []string{"v1.10", "v1.9"},
		},
		{
			name:      "major only versions are compared as semver",
			published: []string{"v2", "v3", "v1"},
			from:      "v1",
			to:        "v3",
			want:      []string{"v3", "v2"},
		},
		{
			name:      "partial versions without v prefix",
			published: []string{"1.9", "1.10", "1.8"},
			from:      "1.8",
			to:        "1.10",
			want:      []string{"1.10", "1.9"},
		},
		{
			name:      "full versions are compared as semver",
			published: []string{"v1.9.0", "v1.10.0", "v1.8.0"},
			from:      "v1.8.0",
			to:        "v1.10.0",
			want:      []string{"v1.10.0", "v1.9.0"},
		},
		{
			// Lenient semver parsing would read these as 2026.0.0 with a pre-release.
			name:      "date tags keep the publication order",
			published: []string{"2026-03-01", "2026-01-15", "2026-02-01", "2026-01-01"},
			from:      "2026-01-01",
			to:        "2026-03-01",
			want:      []string{"2026-03-01", "2026-01-15", "2026-02-01"},
		},
		{
			name:      "other tags keep the publication order",
			published: []string{"release-c", "release-a", "release-b"},
			from:      "release-b",
			to:        "release-c",
			want:      []string{"release-c", "release-a"},
		},
	}

	for _, tt := range tests {
		for _, kind := range []string{"", version.LATESTVERSIONKIND} {
			t.Run(tt.name+"/"+kind, func(t *testing.T) {
				got := SelectReleases(tt.published, func(s string) string { return s }, version.Filter{Kind: kind}, tt.from, tt.to)
				assert.Equal(t, tt.want, got)
			})
		}
	}
}

func TestLooksLikeSemver(t *testing.T) {
	for _, v := range []string{"1", "v1", "1.2", "v1.2", "1.2.3", "v1.2.3", "v1.2.3-rc.1", "1.2.3+build"} {
		assert.True(t, looksLikeSemver(v), v)
	}
	for _, v := range []string{"", "2026-01-02", "release-1.2.3", "v1.2.3.4", "1.2-rc1", "latest"} {
		assert.False(t, looksLikeSemver(v), v)
	}
}
