// Package goprivate tells whether a Go module may be private, following the environment
// variables the go command uses to keep private modules away from public services.
// See https://go.dev/ref/mod#private-modules.
package goprivate

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/module"
)

const (
	// DefaultProxy is the public Go module proxy.
	DefaultProxy = "https://proxy.golang.org"
	// off turns a go command setting off, such as GOSUMDB or GOENV.
	off = "off"
)

var (
	// patternEnvVars name the patterns of module paths the go command treats as private.
	patternEnvVars = []string{"GOPRIVATE", "GONOSUMDB", "GONOPROXY", "GOINSECURE"}
)

// Module returns true when a module path matches GOPRIVATE, GONOSUMDB, GONOPROXY or GOINSECURE,
// or when the checksum database is turned off, a sign that private modules are in use.
// The settings come from the environment, or from the go env file written by "go env -w".
// The match ignores case: a package URL lower-cases module paths, and a private module
// must not reach a third party because of the case of its path.
func Module(path string) bool {
	if strings.TrimSpace(getenv("GOSUMDB")) == off {
		return true
	}

	path = strings.ToLower(path)
	for _, envVar := range patternEnvVars {
		if patterns := getenv(envVar); patterns != "" && module.MatchPrefixPatterns(strings.ToLower(patterns), path) {
			return true
		}
	}

	return false
}

// CustomProxy returns true when a list of Go proxies, in the GOPROXY syntax, names a proxy
// other than the public one, which may serve private modules. An empty list means the GOPROXY
// environment variable.
func CustomProxy(proxies string) bool {
	if strings.TrimSpace(proxies) == "" {
		proxies = getenv("GOPROXY")
	}

	for _, proxy := range strings.FieldsFunc(proxies, func(r rune) bool { return r == ',' || r == '|' }) {
		switch strings.TrimSuffix(strings.TrimSpace(proxy), "/") {
		case "", DefaultProxy, "direct", off:
		default:
			return true
		}
	}

	return false
}

// getenv returns a go command setting: the environment variable when set, otherwise the value
// written with "go env -w", which the go command stores in the file named by GOENV.
func getenv(key string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return goEnvFile()[key]
}

// goEnvFile returns the settings of the go env file, or nothing when it is turned off or unreadable.
func goEnvFile() map[string]string {
	path := os.Getenv("GOENV")
	switch path {
	case off:
		return nil
	case "":
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil
		}
		path = filepath.Join(dir, "go", "env")
	}

	f, err := os.Open(path) //nolint:gosec // G703: GOENV names the go env file, as for the go command
	if err != nil {
		return nil
	}
	defer f.Close()

	settings := map[string]string{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		key, value, ok := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
		if ok && key != "" && !strings.HasPrefix(key, "#") {
			settings[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}

	return settings
}
