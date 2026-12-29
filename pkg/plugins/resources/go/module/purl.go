package gomodule

import (
	"errors"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Go module, such as pkg:golang/github.com/sirupsen/logrus.
// The proxy serving the module does not change its identity.
func (g *GoModule) Purl() (string, error) {
	return modulePurl(g.Spec.Module)
}

// modulePurl returns the package URL of a Go module path.
// The purl specification lower-cases the golang type.
func modulePurl(module string) (string, error) {
	module = strings.Trim(module, "/")
	if module == "" {
		return "", errors.New("missing go module")
	}

	namespace, name := "", module
	if i := strings.LastIndex(module, "/"); i >= 0 {
		namespace, name = module[:i], module[i+1:]
	}

	return purl.Build("golang", namespace, name, nil)
}
