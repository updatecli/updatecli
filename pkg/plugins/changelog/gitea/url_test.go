package gitea

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEscapePathSegments(t *testing.T) {
	assert.Equal(t, "v1.0.0", EscapePathSegments("v1.0.0"))
	assert.Equal(t, "release/v1.1.0", EscapePathSegments("release/v1.1.0"))
	assert.Equal(t, "a%20b/c%3Fd/e%23f", EscapePathSegments("a b/c?d/e#f"))
}
