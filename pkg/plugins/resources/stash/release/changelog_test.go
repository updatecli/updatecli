package release

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/updatecli/updatecli/pkg/core/result"
)

type changelogResource interface {
	Changelog(from, to string) *result.Changelogs
}

var _ changelogResource = (*Stash)(nil)

func TestChangelog(t *testing.T) {
	g := Stash{}
	assert.Nil(t, g.Changelog("v1.0.0", "v1.1.0"))
}
