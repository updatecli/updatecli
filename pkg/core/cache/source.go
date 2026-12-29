package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/pipeline/resource"
	"github.com/updatecli/updatecli/pkg/plugins/utils/pathresolver"
)

// SourceEntry stores the cached result of a source execution.
// Transformers are not included — they are re-applied on cache hit so that
// sources sharing the same underlying resource config but different transformer
// chains each get the correctly transformed output.
type SourceEntry struct {
	Information string // Raw value returned by the plugin, before transformers
	Description string
	Result      string // SUCCESS / FAILURE / etc.
	Purl        string // Package identity inferred by the plugin, without version
}

// SourceCache is a thread-safe in-memory cache for source execution results,
// keyed by SHA256 of the sanitized resource configuration.
// The cache lives for the duration of one updatecli execution and is shared
// across all pipelines, allowing identical sources to be executed only once.
//
// NOTE: today pipelines run sequentially and DAG nodes are serialized by a
// mutex, so concurrent cache misses for the same key cannot happen. If pipeline
// execution is ever parallelized, consider adding a singleflight.Group to
// coalesce concurrent lookups for the same key.
type SourceCache struct {
	mu      sync.RWMutex
	entries map[string]SourceEntry
}

// NewSourceCache creates a new empty source cache.
func NewSourceCache() *SourceCache {
	return &SourceCache{
		entries: make(map[string]SourceEntry),
	}
}

// SCMIdentity is the resolved repo URL and source branch a source reads from.
// Credentials are excluded: they live in separate Config fields and do not
// change the fetched content.
type SCMIdentity struct {
	URL    string `json:"url"`
	Branch string `json:"branch"`
}

// cacheKeyInput contains only the fields that determine what a source plugin
// returns. Name, Transformers, DependsOn, and the SCMID label are excluded so
// that sources with identical plugin config share the same cache entry
// regardless of how they are named or wired in different pipelines. The
// resolved SCM URL+branch are included because the same SCMID label in two
// pipelines can point at different repositories (issue #8522).
//
// BaseDir is included because relative paths resolve against it: two manifests with
// "relativepaths: manifest" can declare the same spec and still read different files.
//
// ManifestDir is included, only for a spec using a "manifest://" path, for the same
// reason: two policies can declare the same "manifest://" path for different files.
type cacheKeyInput struct {
	Kind        string       `json:"kind"`
	Spec        any          `json:"spec"`
	SCM         *SCMIdentity `json:"scm,omitempty"`
	BaseDir     string       `json:"basedir,omitempty"`
	ManifestDir string       `json:"manifestdir,omitempty"`
}

// Key computes a cache key from a ResourceConfig and, when bound to an SCM,
// the resolved SCM identity. Pass scm=nil for sources that run without an SCM;
// the omitempty tag on cacheKeyInput.SCM keeps the hash identical to the
// pre-SCM form in that case. baseDir is the directory the source resolves its
// relative paths against; an empty value, the default, leaves the hash unchanged
// too. manifestDir is the directory holding the manifest; it only counts for a spec
// using a "manifest://" path, so sources without one still share their cache entry
// across manifests. Returns empty string when hashing fails; callers treat that as a
// cache miss.
//
// Spec fields holding secrets are safe to include: only the SHA256 digest is
// ever stored or logged.
func Key(rc resource.ResourceConfig, scm *SCMIdentity, baseDir, manifestDir string) string {
	// Validates the kind and spec before caching anything under this config.
	if _, err := resource.New(rc); err != nil {
		log.Debugf("source cache: failed to instantiate resource for key: %v", err)
		return ""
	}

	spec, err := json.Marshal(rc.Spec)
	if err != nil {
		log.Debugf("source cache: failed to marshal spec for key: %v", err)
		return ""
	}

	if !bytes.Contains(spec, []byte(pathresolver.ManifestPrefix)) {
		manifestDir = ""
	}

	data, err := json.Marshal(cacheKeyInput{
		Kind:        rc.Kind,
		Spec:        rc.Spec,
		SCM:         scm,
		BaseDir:     baseDir,
		ManifestDir: manifestDir,
	})
	if err != nil {
		log.Debugf("source cache: failed to marshal config for key: %v", err)
		return ""
	}

	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Get retrieves a cached source entry. Returns the entry and true if found.
func (c *SourceCache) Get(key string) (SourceEntry, bool) {
	if key == "" {
		return SourceEntry{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.entries[key]
	return entry, ok
}

// Set stores a source entry in the cache.
func (c *SourceCache) Set(key string, entry SourceEntry) {
	if key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = entry
}

// Len returns the number of entries currently held in the cache.
func (c *SourceCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}
