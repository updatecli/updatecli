package registry

import (
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/purl"
)

const (
	// defaultRegistryHostname is the public Terraform registry.
	defaultRegistryHostname = "registry.terraform.io"
	// qualifierType tells a provider from a module, as both share the terraform purl type.
	qualifierType = "type"
)

// Purl returns the package URL of the Terraform provider or module, read from the
// parsed registry address, so "rawstring" and the separate fields give the same purl:
//
//   - pkg:terraform/<namespace>/<type>?type=provider
//   - pkg:terraform/<namespace>/<name>/<targetsystem>?type=module
//
// A module is identified by its three registry segments, as one name can exist for
// several target systems. A registry other than registry.terraform.io is set as the
// "repository_url" qualifier, as its hostname.
func (t *TerraformRegistry) Purl() (string, error) {
	r := t.registryAddress
	qualifiers := map[string]string{qualifierType: r.registryType}

	var namespace, name string
	switch r.registryType {
	case TypeProvider:
		namespace, name = r.provider.Namespace, r.provider.Type
	case TypeModule:
		namespace = r.module.Package.Namespace + "/" + r.module.Package.Name
		name = r.module.Package.TargetSystem
	default:
		return "", fmt.Errorf("unknown terraform registry type %q", r.registryType)
	}

	if host := strings.ToLower(r.Hostname()); host != defaultRegistryHostname {
		qualifiers[purl.QualifierRepositoryURL] = host
	}

	return purl.Build("terraform", namespace, name, qualifiers)
}
