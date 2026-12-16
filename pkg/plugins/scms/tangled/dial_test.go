package tangled

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

func TestKnotReadDeadline(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	c, err := dialKnot(ctx, "tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// The TCP connection succeeds, but no SSH greeting arrives.
	timer := time.AfterFunc(5*time.Second, func() { c.Close() })
	defer timer.Stop()
	_, err = c.Read(make([]byte, 1))
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("read: %v", err)
	}
}
