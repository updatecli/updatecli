package cargopackage

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/plugins/utils/cargo"
)

func TestPurl(t *testing.T) {
	tests := []struct {
		name    string
		spec    Spec
		want    string
		wantErr bool
	}{
		{name: "crates.io", spec: Spec{Package: "serde"}, want: "pkg:cargo/serde"},
		{name: "crates.io sparse index", spec: Spec{Package: "serde", Registry: cargo.Registry{URL: "https://index.crates.io/"}}, want: "pkg:cargo/serde"},
		{
			name: "custom registry",
			spec: Spec{Package: "serde", Registry: cargo.Registry{URL: "https://cargo.example.com/index"}},
			want: "pkg:cargo/serde?repository_url=https:%2F%2Fcargo.example.com%2Findex",
		},
		{
			name: "deprecated indexurl",
			spec: Spec{Package: "serde", IndexUrl: "https://cargo.example.com/index/"},
			want: "pkg:cargo/serde?repository_url=https:%2F%2Fcargo.example.com%2Findex",
		},
		{name: "local registry directory", spec: Spec{Package: "serde", Registry: cargo.Registry{RootDir: "/tmp/index"}}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cp, err := New(tt.spec, false)
			require.NoError(t, err)

			got, err := cp.Purl()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPurlFromSCM(t *testing.T) {
	tests := []struct {
		name    string
		scmURL  string
		want    string
		wantErr bool
	}{
		{
			name:   "private registry index",
			scmURL: "https://bot:s3cr3t@git.example.com/team/cargo-index.git",
			want:   "pkg:cargo/internal-crate?repository_url=https:%2F%2Fgit.example.com%2Fteam%2Fcargo-index.git",
		},
		{
			name:   "crates.io index",
			scmURL: "https://github.com/rust-lang/crates.io-index.git",
			want:   "pkg:cargo/internal-crate",
		},
		{name: "scp-like url", scmURL: "git@git.example.com:team/cargo-index.git", wantErr: true},
		{name: "credentials without scheme", scmURL: "oauth2:glpat-secret@gitlab.example.com:org/index.git", wantErr: true},
		{name: "local path without scheme", scmURL: "alice.work/crates-index.git", wantErr: true},
		{name: "local repository without scheme", scmURL: "crates-index.git", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cp, err := New(Spec{Package: "internal-crate"}, true)
			require.NoError(t, err)

			// Through an scm, the registry is only known from the scm url.
			got, err := cp.Purl()
			require.NoError(t, err)
			assert.Empty(t, got)

			got, err = cp.PurlFromSCM(tt.scmURL)
			if tt.wantErr {
				require.Error(t, err)
				assert.NotContains(t, err.Error(), "glpat-secret")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPurlFromSCMWithoutSCM(t *testing.T) {
	cp, err := New(Spec{Package: "serde"}, false)
	require.NoError(t, err)

	got, err := cp.PurlFromSCM("https://git.example.com/team/cargo-index.git")
	require.NoError(t, err)
	assert.Empty(t, got)
}
