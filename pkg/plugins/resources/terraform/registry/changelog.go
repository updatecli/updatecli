package registry

import (
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/plugins/changelog/forge"
)

func (t *TerraformRegistry) Changelog(from, to string) *result.Changelogs {
	return forge.Search(t.scm, from, to)
}
