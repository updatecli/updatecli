package gomod

import (
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Go module read from the go.mod file, or the one
// of the Go toolchain when no module is set and the "go" directive is read.
func (g *GoMod) Purl() (string, error) {
	if g.kind == kindGolang {
		return purl.Build("golang", "", "stdlib", nil)
	}

	module := strings.Trim(g.spec.Module, "/")
	namespace, name := "", module
	if i := strings.LastIndex(module, "/"); i >= 0 {
		namespace, name = module[:i], module[i+1:]
	}

	return purl.Build("golang", namespace, name, nil)
}
