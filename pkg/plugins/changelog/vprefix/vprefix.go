// Package vprefix matches versions with and without a leading "v".
// Package registries such as npm and PyPI, and transformers such as
// trimprefix, drop the prefix, while release tags on forges often keep it.
package vprefix

import "strings"

// Equal reports whether a release tag and a version match, ignoring a leading "v".
func Equal(tag, version string) bool {
	return strings.TrimPrefix(tag, "v") == strings.TrimPrefix(version, "v")
}
