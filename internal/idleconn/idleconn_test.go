package idleconn

import (
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// Traffic keeps the connection alive well past the timeout.
func TestActiveConnectionOutlivesTimeout(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	const timeout = 100 * time.Millisecond
	c := New(a, timeout)

	go func() {
		buf := make([]byte, 1)
		for {
			if _, err := b.Read(buf); err != nil {
				return
			}
		}
	}()
	deadline := time.Now().Add(4 * timeout)
	for time.Now().Before(deadline) {
		if _, err := c.Write([]byte{1}); err != nil {
			t.Fatalf("write failed on an active connection: %v", err)
		}
		time.Sleep(timeout / 4)
	}
}

// Silence for longer than the timeout fails the read.
func TestIdleConnectionTimesOut(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	c := New(a, 50*time.Millisecond)

	start := time.Now()
	_, err := c.Read(make([]byte, 1))
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("timed out too late: %v", elapsed)
	}
}
