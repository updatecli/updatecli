package pullrequest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	// sessionMargin is how long a cached PDS session must still be valid to be reused.
	sessionMargin = 5 * time.Minute
)

var (
	// sessions keeps PDS sessions in memory for the duration of one execution. PDSs
	// rate limit session creation, so pull requests sharing an account share a session.
	sessions = sessionCache{entries: map[string]session{}}
)

type session struct {
	accessJwt string
	expires   time.Time
}

type sessionCache struct {
	mu      sync.Mutex
	entries map[string]session
}

// sessionKey identifies an account on a PDS. The password is hashed so a changed
// password never reuses a session created with the previous one.
func sessionKey(pds, username, password string) string {
	return fmt.Sprintf("%s\n%s\n%x", strings.TrimRight(pds, "/"), username, sha256.Sum256([]byte(password)))
}

// get returns the access token of a session still valid for sessionMargin.
func (c *sessionCache) get(key string, now time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.entries[key]
	if !ok || now.Add(sessionMargin).After(s.expires) {
		return "", false
	}
	return s.accessJwt, true
}

// put caches a session until its access token expires. A token whose expiry
// can't be read isn't cached.
func (c *sessionCache) put(key, accessJwt string) {
	expires, ok := tokenExpiry(accessJwt)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = session{accessJwt: accessJwt, expires: expires}
}

func (c *sessionCache) forget(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
}

// tokenExpiry reads the "exp" claim of a JWT without verifying it: the PDS that
// issued the token verifies it, Updatecli only needs to know when to log in again.
func tokenExpiry(jwt string) (time.Time, bool) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp <= 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}
