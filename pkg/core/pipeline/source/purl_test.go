package source

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/updatecli/updatecli/pkg/core/cache"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/core/result"
	"github.com/updatecli/updatecli/pkg/core/transformer"
)

// identifiedResource is a resource knowing the package it queries.
type identifiedResource struct {
	resource.Resource
	purl string
	err  error
}

func (r identifiedResource) Purl() (string, error) {
	return r.purl, r.err
}

// scmResource is a resource reading the git repository of its scm.
type scmResource struct {
	identifiedResource
}

func (r scmResource) PurlFromSCM(scmURL string) (string, error) {
	return "from:" + scmURL, nil
}

// anonymousResource is a resource not knowing the package it queries.
type anonymousResource struct {
	resource.Resource
}

func TestInferPurl(t *testing.T) {
	assert.Equal(t, "pkg:golang/stdlib", inferPurl(identifiedResource{purl: "pkg:golang/stdlib"}, ""))
	assert.Empty(t, inferPurl(anonymousResource{}, "https://github.com/a/b"), "a resource without identity reports none")
	assert.Empty(t, inferPurl(identifiedResource{err: errors.New("boom")}, ""), "a failure is not an identity")

	assert.Equal(t, "from:https://github.com/a/b", inferPurl(scmResource{}, "https://github.com/a/b"),
		"a resource reading its scm repository is identified by the scm url")
	assert.Equal(t, "pkg:github/x/y", inferPurl(scmResource{identifiedResource{purl: "pkg:github/x/y"}}, "https://github.com/a/b"),
		"the spec repository wins over the scm one")
	assert.Empty(t, inferPurl(scmResource{}, ""), "without scm there is nothing to read")
	assert.Empty(t, inferPurl(scmResource{identifiedResource{err: errors.New("boom")}}, "https://github.com/a/b"),
		"a failure is not hidden by the scm url")
}

func newShellSource(purl string) Source {
	return Source{
		Result: &result.Source{},
		Config: Config{
			ResourceConfig: resource.ResourceConfig{
				Kind: "shell",
				Spec: map[string]any{"command": "echo 1.2.3"},
			},
			Purl: purl,
		},
	}
}

func TestRunPurl(t *testing.T) {
	t.Run("a kind without identity reports none", func(t *testing.T) {
		s := newShellSource("")
		require.NoError(t, s.Run(context.Background(), nil))
		assert.Equal(t, "1.2.3", s.Result.Information)
		assert.Empty(t, s.Result.Purl)
	})

	t.Run("the manifest purl is reported", func(t *testing.T) {
		s := newShellSource("pkg:golang/stdlib")
		require.NoError(t, s.Run(context.Background(), nil))
		assert.Equal(t, "pkg:golang/stdlib", s.Result.Purl)
	})

	t.Run("a cache hit keeps the inferred purl and the manifest one still wins", func(t *testing.T) {
		sourceCache := cache.NewSourceCache()
		first := newShellSource("")
		key := cache.Key(first.Config.ResourceConfig, nil, first.BaseDir, first.Assets.Dir)
		sourceCache.Set(key, cache.SourceEntry{
			Information: "9.9.9",
			Result:      result.SUCCESS,
			Purl:        "pkg:generic/cached",
		})

		require.NoError(t, first.Run(context.Background(), sourceCache))
		assert.Equal(t, "9.9.9", first.Result.Information, "the value must come from the cache")
		assert.Equal(t, "pkg:generic/cached", first.Result.Purl)

		overridden := newShellSource("pkg:golang/stdlib")
		require.NoError(t, overridden.Run(context.Background(), sourceCache))
		assert.Equal(t, "pkg:golang/stdlib", overridden.Result.Purl)
	})
}

func TestValidatePurl(t *testing.T) {
	tests := []struct {
		name    string
		purl    string
		want    string
		wantErr bool
	}{
		{name: "no purl", purl: ""},
		{name: "canonicalized", purl: "pkg:GitHub/Golang/Go", want: "pkg:github/golang/go"},
		{name: "invalid", purl: "golang", wantErr: true},
		{name: "with a version", purl: "pkg:npm/left-pad@1.0.0", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{
				ResourceConfig: resource.ResourceConfig{Kind: "shell"},
				Purl:           tt.purl,
			}
			err := c.Validate()
			if tt.wantErr {
				require.ErrorIs(t, err, ErrWrongConfig)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, c.Purl)
		})
	}
}

func TestRunTransformedInformation(t *testing.T) {
	t.Run("without transformer it is the raw value", func(t *testing.T) {
		s := newShellSource("")
		require.NoError(t, s.Run(context.Background(), nil))
		assert.Equal(t, "1.2.3", s.Result.Information)
		assert.Equal(t, "1.2.3", s.Result.TransformedInformation)
	})

	t.Run("with transformers it is the value handed to targets", func(t *testing.T) {
		s := newShellSource("")
		s.Config.Spec = map[string]any{"command": "echo go 1.2.3"}
		s.Config.Transformers = transformer.Transformers{{TrimPrefix: "go "}}
		require.NoError(t, s.Run(context.Background(), nil))
		assert.Equal(t, "go 1.2.3", s.Result.Information, "the raw value is kept")
		assert.Equal(t, "1.2.3", s.Result.TransformedInformation)
		assert.Equal(t, s.Output, s.Result.TransformedInformation)
	})

	t.Run("a cache hit applies the transformers of the source", func(t *testing.T) {
		sourceCache := cache.NewSourceCache()
		s := newShellSource("")
		key := cache.Key(s.Config.ResourceConfig, nil, s.BaseDir, s.Assets.Dir)
		sourceCache.Set(key, cache.SourceEntry{Information: "v9.9.9", Result: result.SUCCESS})
		s.Config.Transformers = transformer.Transformers{{TrimPrefix: "v"}}

		require.NoError(t, s.Run(context.Background(), sourceCache))
		assert.Equal(t, "v9.9.9", s.Result.Information)
		assert.Equal(t, "9.9.9", s.Result.TransformedInformation)
	})
}
