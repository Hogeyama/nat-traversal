// Package idleconn turns a connection deadline into an idle timeout.
package idleconn

import (
	"net"
	"time"
)

// Conn pushes the deadline of the wrapped connection forward on every Read
// and Write, so the connection fails only after timeout passes with no
// traffic in either direction. A single SetDeadline call instead is an
// absolute limit that ends even an active session.
//
// The wrapped connection is a field rather than embedded on purpose: io.Copy
// prefers WriterTo/ReaderFrom when the source or destination implements
// them, and an embedded connection exposing those would move data without
// going through Read/Write, so the deadline would never be extended.
type Conn struct {
	c       net.Conn
	timeout time.Duration
}

// New wraps c with the given idle timeout.
func New(c net.Conn, timeout time.Duration) *Conn {
	return &Conn{c: c, timeout: timeout}
}

func (c *Conn) extend() error {
	return c.c.SetDeadline(time.Now().Add(c.timeout))
}

// Read reads from the wrapped connection after extending its deadline.
func (c *Conn) Read(p []byte) (int, error) {
	if err := c.extend(); err != nil {
		return 0, err
	}
	return c.c.Read(p)
}

// Write writes to the wrapped connection after extending its deadline.
func (c *Conn) Write(p []byte) (int, error) {
	if err := c.extend(); err != nil {
		return 0, err
	}
	return c.c.Write(p)
}
