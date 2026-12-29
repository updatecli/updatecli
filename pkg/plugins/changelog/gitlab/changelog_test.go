package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCatalogIDNormalizesInstanceURL(t *testing.T) {
	// The gitlab/release resource and the forge lookup spell the instance
	// differently, and should still share one release listing.
	want := (&Changelog{URL: "https://gitlab.com", Project: "group/project"}).catalogID()
	for _, url := range []string{"", "gitlab.com", "https://gitlab.com/", "https://GitLab.com/api/v4", "https://gitlab.com/api/v4/"} {
		got := (&Changelog{URL: url, Project: "group/project"}).catalogID()
		assert.Equal(t, want, got, url)
	}

	withToken := (&Changelog{URL: "https://gitlab.com", Project: "group/project", Token: "secret"}).catalogID()
	assert.NotEqual(t, want, withToken)
	assert.NotContains(t, withToken, "secret")
}
