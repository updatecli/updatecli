package gomodule

import (
	"errors"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
	"github.com/updatecli/updatecli/pkg/plugins/utils/goprivate"
)

// Purl returns the package URL of the Go module, such as pkg:golang/github.com/sirupsen/logrus.
// The proxy serving the module does not change its identity.
func (g *GoModule) Purl() (string, error) {
	return modulePurl(g.Spec.Module)
}

// MayBePrivate returns true when the module path matches the go command private settings, such as
// GOPRIVATE, or when the module is read through a proxy other than the public one, from the spec or
// from GOPROXY, which may serve private modules. The proxy is not part of the package URL, so the
// pipeline relies on this to keep the module name away from third parties.
func (g *GoModule) MayBePrivate() bool {
	return goprivate.Module(g.Spec.Module) || goprivate.CustomProxy(g.Spec.Proxy)
}

// PackageName returns the module path, whose case the package URL loses.
func (g *GoModule) PackageName() string {
	return strings.Trim(g.Spec.Module, "/")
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
