package dockerdigest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/plugins/resources/dockerimage"
)

func TestChangelogVersions(t *testing.T) {
	digest := "sha256:5adf7d6361895c0452f248d2b823ae56c4c44e4c2bb3bc0edd011c2fd5abd61b"

	testdata := []struct {
		name         string
		spec         Spec
		from, to     string
		expectedFrom dockerimage.ImageVersion
		expectedTo   dockerimage.ImageVersion
	}{
		{
			name:         "tag and digest, as a compose target pins them",
			spec:         Spec{Image: "nginx", Tag: "1.27"},
			from:         "nginx:1.25@" + digest,
			to:           "1.27@" + digest,
			expectedFrom: dockerimage.ImageVersion{Tag: "1.25", Digest: digest},
			expectedTo:   dockerimage.ImageVersion{Tag: "1.27", Digest: digest},
		},
		{
			name:         "hidetag returns only the digest of the spec tag",
			spec:         Spec{Image: "nginx", Tag: "1.27", HideTag: true},
			from:         "unknown",
			to:           "@" + digest,
			expectedFrom: dockerimage.ImageVersion{Tag: "unknown"},
			expectedTo:   dockerimage.ImageVersion{Tag: "1.27", Digest: digest},
		},
		{
			name:       "hidetag without tag resolves latest",
			spec:       Spec{Image: "nginx", HideTag: true},
			to:         "@" + digest,
			expectedTo: dockerimage.ImageVersion{Tag: "latest", Digest: digest},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			d, err := New(tt.spec)
			require.NoError(t, err)

			from, to := d.changelogVersions(tt.from, tt.to)
			assert.Equal(t, tt.expectedFrom, from)
			assert.Equal(t, tt.expectedTo, to)
		})
	}
}
