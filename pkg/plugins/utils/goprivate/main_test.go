package goprivate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, envVar := range append([]string{"GOSUMDB", "GOPROXY"}, patternEnvVars...) {
		t.Setenv(envVar, "")
	}
	t.Setenv("GOENV", "off")
}

func TestGoEnvFile(t *testing.T) {
	clearEnv(t)
	envFile := filepath.Join(t.TempDir(), "env")
	require.NoError(t, os.WriteFile(envFile, []byte("# comment\nGOPRIVATE=github.com/corp\nGOPROXY=https://goproxy.corp.example\n"), 0o600))
	t.Setenv("GOENV", envFile)

	assert.True(t, Module("github.com/corp/lib"))
	assert.False(t, Module("github.com/other/lib"))
	assert.True(t, CustomProxy(""))

	// The environment wins over the file.
	t.Setenv("GOPROXY", "https://proxy.golang.org,direct")
	assert.False(t, CustomProxy(""))

	t.Setenv("GOENV", filepath.Join(t.TempDir(), "missing"))
	assert.False(t, Module("github.com/corp/lib"))
}

func TestModule(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		path     string
		expected bool
	}{
		{name: "no setting", path: "github.com/corp/lib"},
		{name: "GOPRIVATE", env: map[string]string{"GOPRIVATE": "github.com/corp"}, path: "github.com/corp/lib", expected: true},
		{name: "GOPRIVATE ignores case", env: map[string]string{"GOPRIVATE": "github.com/MyCorp"}, path: "github.com/mycorp/private", expected: true},
		{name: "path case ignored", env: map[string]string{"GOPRIVATE": "github.com/mycorp"}, path: "github.com/MyCorp/Private", expected: true},
		{name: "GONOSUMDB glob", env: map[string]string{"GONOSUMDB": "*.corp.example"}, path: "git.corp.example/team/lib", expected: true},
		{name: "GONOPROXY", env: map[string]string{"GONOPROXY": "github.com/corp"}, path: "github.com/corp/lib", expected: true},
		{name: "GOINSECURE", env: map[string]string{"GOINSECURE": "git.corp.example"}, path: "git.corp.example/lib", expected: true},
		{name: "GOSUMDB off", env: map[string]string{"GOSUMDB": "off"}, path: "github.com/sirupsen/logrus", expected: true},
		{name: "other module", env: map[string]string{"GOPRIVATE": "github.com/corp"}, path: "github.com/other/lib"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			assert.Equal(t, tt.expected, Module(tt.path))
		})
	}
}

func TestCustomProxy(t *testing.T) {
	tests := []struct {
		proxy    string
		env      string
		expected bool
	}{
		{},
		{proxy: "https://proxy.golang.org"},
		{proxy: "https://proxy.golang.org/,direct"},
		{proxy: "https://proxy.golang.org|off"},
		{proxy: "https://goproxy.corp.example", expected: true},
		{proxy: "https://proxy.golang.org,https://goproxy.corp.example", expected: true},
		{env: "https://artifactory.corp.example/api/go/virtual", expected: true},
		{env: "https://proxy.golang.org,direct"},
		{proxy: "https://proxy.golang.org", env: "https://artifactory.corp.example"},
	}

	for _, tt := range tests {
		t.Run(tt.proxy+"|"+tt.env, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("GOPROXY", tt.env)
			assert.Equal(t, tt.expected, CustomProxy(tt.proxy))
		})
	}
}

// TestGoEnvFileLongLine checks that a line longer than a bufio.Scanner token doesn't hide the
// settings after it.
func TestGoEnvFileLongLine(t *testing.T) {
	clearEnv(t)
	envFile := filepath.Join(t.TempDir(), "env")
	content := "GOFLAGS=" + strings.Repeat("x", 200*1024) + "\nGOPRIVATE=github.com/corp\n"
	require.NoError(t, os.WriteFile(envFile, []byte(content), 0o600))
	t.Setenv("GOENV", envFile)

	assert.True(t, Module("github.com/corp/lib"))
	assert.False(t, Module("github.com/other/lib"))
}

// TestGoEnvFileUnreadable checks that a go env file that exists but cannot be read makes
// every module private and assumes a custom proxy, as it may hold such settings.
func TestGoEnvFileUnreadable(t *testing.T) {
	clearEnv(t)
	t.Setenv("GOENV", t.TempDir())

	assert.True(t, Module("github.com/other/lib"))
	assert.True(t, CustomProxy(""))
}
