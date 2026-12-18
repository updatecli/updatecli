package temurin

import (
	"github.com/updatecli/updatecli/pkg/core/purl"
)

// Purl returns the package URL of the Eclipse Temurin JDK. The purl specification has
// no type for JDK distributions, hence the generic type. The release line, platform
// or image type do not change the identity.
func (t *Temurin) Purl() (string, error) {
	return purl.Build("generic", "adoptium", "temurin", nil)
}
