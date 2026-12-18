package language

import (
	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Go toolchain, the form OSV and govulncheck use.
func (l *Language) Purl() (string, error) {
	return purl.Build("golang", "", "stdlib", nil)
}

// PackageName returns the name OSV gives the Go toolchain.
func (l *Language) PackageName() string {
	return "stdlib"
}
