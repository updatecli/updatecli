package engine

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/config"
	"github.com/updatecli/updatecli/pkg/core/engine/manifest"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/source"
	"github.com/updatecli/updatecli/pkg/plugins/resources/updateclihttp"
	githubscm "github.com/updatecli/updatecli/pkg/plugins/scms/github"
)

func TestAutodiscoveryManifestFingerprintIgnoresSecrets(t *testing.T) {
	t.Parallel()

	manifestWithFirstSecrets := config.Spec{
		Name: "discovered manifest",
		Sources: map[string]source.Config{
			"version": {
				ResourceConfig: resource.ResourceConfig{
					Name: "version",
					Kind: "http",
					// #nosec G101 -- This URL is not real and is only used for testing the fingerprinting logic.
					Spec: updateclihttp.Spec{
						Url:                  "https://user:first-secret@example.com/releases/latest",
						ReturnResponseHeader: "etag",
					},
				},
			},
		},
		SCMs: map[string]scm.Config{
			"default": {
				Kind: "github",
				Spec: githubscm.Spec{
					Owner:      "updatecli",
					Repository: "updatecli",
					Token:      "first-token",
					Branch:     "main",
				},
			},
		},
	}

	manifestWithSecondSecrets := config.Spec{
		Name: "discovered manifest",
		Sources: map[string]source.Config{
			"version": {
				ResourceConfig: resource.ResourceConfig{
					Name: "version",
					Kind: "http",
					Spec: updateclihttp.Spec{
						// #nosec G101 -- This URL is not real and is only used for testing the fingerprinting logic.
						Url:                  "https://user:second-secret@example.com/releases/latest",
						ReturnResponseHeader: "etag",
					},
				},
			},
		},
		SCMs: map[string]scm.Config{
			"default": {
				Kind: "github",
				Spec: githubscm.Spec{
					Owner:      "updatecli",
					Repository: "updatecli",
					Token:      "second-token",
					Branch:     "main",
				},
			},
		},
	}

	firstFingerprint, err := autodiscoveryManifestFingerprint(manifestWithFirstSecrets, "parent-pipeline")
	require.NoError(t, err)

	secondFingerprint, err := autodiscoveryManifestFingerprint(manifestWithSecondSecrets, "parent-pipeline")
	require.NoError(t, err)

	require.Equal(t, firstFingerprint, secondFingerprint)
}

func TestAutodiscoveryManifestFingerprintTracksSanitizedIdentity(t *testing.T) {
	t.Parallel()

	manifestA := config.Spec{
		Name: "discovered manifest",
		Sources: map[string]source.Config{
			"version": {
				ResourceConfig: resource.ResourceConfig{
					Name: "version",
					Kind: "http",
					Spec: updateclihttp.Spec{
						Url:                  "https://example.com/releases/latest",
						ReturnResponseHeader: "etag",
					},
				},
			},
		},
		SCMs: map[string]scm.Config{
			"default": {
				Kind: "github",
				Spec: githubscm.Spec{
					Owner:      "updatecli",
					Repository: "updatecli",
					Branch:     "main",
				},
			},
		},
	}

	manifestB := config.Spec{
		Name: "discovered manifest",
		Sources: map[string]source.Config{
			"version": {
				ResourceConfig: resource.ResourceConfig{
					Name: "version",
					Kind: "http",
					Spec: updateclihttp.Spec{
						Url:                  "https://example.com/releases/stable",
						ReturnResponseHeader: "etag",
					},
				},
			},
		},
		SCMs: map[string]scm.Config{
			"default": {
				Kind: "github",
				Spec: githubscm.Spec{
					Owner:      "updatecli",
					Repository: "website",
					Branch:     "main",
				},
			},
		},
	}

	fingerprintA, err := autodiscoveryManifestFingerprint(manifestA, "parent-pipeline")
	require.NoError(t, err)

	fingerprintB, err := autodiscoveryManifestFingerprint(manifestB, "parent-pipeline")
	require.NoError(t, err)

	require.NotEqual(t, fingerprintA, fingerprintB)
}

func TestIgnoreLabelsOnGeneratedPipelines(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("Dockerfile", []byte("FROM alpine:3.20.3\n"), 0600))
	require.NoError(t, os.WriteFile("updatecli.yaml", []byte(`
name: Container updates
pipelineid: containers
labels:
  team: core
autodiscovery:
  crawlers:
    dockerfile:
`), 0600))

	for _, tt := range []struct {
		ignore   map[string]string
		children int
	}{
		{map[string]string{"team": "other"}, 1},
		{map[string]string{"team": "core"}, 0},
		{map[string]string{"updatecli.io/autodiscovery": "dockerfile"}, 0},
	} {
		e := Engine{}
		e.Options.Manifests = []manifest.Manifest{{}}
		e.Options.Labels.Ignore = tt.ignore
		require.NoError(t, e.LoadConfigurations())
		require.Len(t, e.Pipelines, 1)
		require.NoError(t, e.LoadAutoDiscovery(t.Context(), false))
		require.Len(t, e.Pipelines[1:], tt.children, "ignore %v", tt.ignore)
	}
}
