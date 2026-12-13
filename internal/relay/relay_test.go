package relay

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/stun/v3"
)

func listen(t *testing.T) *net.UDPConn {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// fakeSTUN answers with 192.0.2.1 and the port it is told to claim.
func fakeSTUN(t *testing.T, port *atomic.Int32) string {
	c := listen(t)
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			req := stun.Message{Raw: append([]byte(nil), buf[:n]...)}
			if req.Decode() != nil {
				continue
			}
			res := stun.MustBuild(&req, stun.BindingSuccess,
				&stun.XORMappedAddress{IP: net.IPv4(192, 0, 2, 1), Port: int(port.Load())})
			c.WriteToUDP(res.Raw, from)
		}
	}()
	return c.LocalAddr().String()
}

// echo stands in for WireGuard.
func echo(t *testing.T) string {
	c := listen(t)
	go func() {
		buf := make([]byte, 65535)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			c.WriteToUDP(buf[:n], from)
		}
	}()
	return c.LocalAddr().String()
}

// picky answers only packets that end in 'y', as WireGuard answers only peers
// it knows.
func picky(t *testing.T) string {
	c := listen(t)
	go func() {
		buf := make([]byte, 65535)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n > 0 && buf[n-1] == 'y' {
				c.WriteToUDP(buf[:n], from)
			}
		}
	}()
	return c.LocalAddr().String()
}

func start(t *testing.T, change func(*Config)) *Relay {
	t.Helper()
	cfg := NewDefaultConfig()
	cfg.Target = echo(t)
	cfg.STUNServer = fakeSTUN(t, new(atomic.Int32))
	cfg.Publish = func(context.Context, netip.AddrPort) error { return nil }
	cfg.KeepaliveInterval = 20 * time.Millisecond
	cfg.RetryInterval = 10 * time.Millisecond
	change(&cfg)
	r, err := New(cfg, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	return r
}

func initiation(tag byte) []byte {
	p := make([]byte, 148)
	p[0], p[147] = 1, tag
	return p
}

// exchange sends a packet and returns the answer, or nil if there is none.
func exchange(t *testing.T, c *net.UDPConn, r *Relay, packet []byte) []byte {
	t.Helper()
	if _, err := c.WriteToUDPAddrPort(packet, r.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	buf := make([]byte, 65535)
	n, err := c.Read(buf)
	if err != nil {
		return nil
	}
	return buf[:n]
}

func TestRelaysEachPeerSeparately(t *testing.T) {
	r := start(t, func(*Config) {})
	a, b := listen(t), listen(t)
	for _, c := range []struct {
		conn   *net.UDPConn
		packet []byte
	}{{a, initiation('a')}, {b, initiation('b')}, {a, []byte{4, 0, 0, 0, 'x'}}} {
		if got := exchange(t, c.conn, r, c.packet); !bytes.Equal(got, c.packet) {
			t.Errorf("got %d bytes back, want %d", len(got), len(c.packet))
		}
	}
}

func TestDropsStrangersAndLimitsSessions(t *testing.T) {
	r := start(t, func(c *Config) { c.MaxSessions = 1 })
	if got := exchange(t, listen(t), r, []byte("hello")); got != nil {
		t.Errorf("a packet that is not a handshake was relayed")
	}
	first := listen(t)
	if exchange(t, first, r, initiation(1)) == nil {
		t.Fatal("the first session was refused")
	}
	if exchange(t, listen(t), r, initiation(2)) != nil {
		t.Error("a session over the limit was accepted")
	}
}

func TestExpiresSessions(t *testing.T) {
	r := start(t, func(c *Config) { c.SessionTimeout, c.ProbeTimeout = 50*time.Millisecond, 50*time.Millisecond })
	c := listen(t)
	if exchange(t, c, r, initiation(1)) == nil {
		t.Fatal("no answer")
	}
	time.Sleep(200 * time.Millisecond)
	if exchange(t, c, r, []byte{4, 0, 0, 0}) != nil {
		t.Error("the session is still open")
	}
}

func TestStrangersCannotKeepSessionsOpen(t *testing.T) {
	r := start(t, func(c *Config) { c.Target, c.ProbeTimeout = picky(t), 50*time.Millisecond })
	c := listen(t)
	// Opens a session, then keeps sending on it for longer than ProbeTimeout.
	for i := range 30 {
		packet := []byte{4, 0, 0, 0}
		if i == 0 {
			packet = initiation('n')
		}
		if _, err := c.WriteToUDPAddrPort(packet, r.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.sessions) != 0 {
		t.Error("the stranger's session is still open")
	}
}

func TestStrangersGiveWayToNewPeers(t *testing.T) {
	r := start(t, func(c *Config) { c.Target, c.MaxSessions = picky(t), 2 })
	peer := listen(t)
	if exchange(t, peer, r, initiation('y')) == nil {
		t.Fatal("no answer")
	}
	if exchange(t, listen(t), r, initiation('n')) != nil {
		t.Fatal("the stranger was answered")
	}
	if exchange(t, listen(t), r, initiation('y')) == nil {
		t.Error("a stranger's session kept a peer out")
	}
	// Both sessions are answered now, so neither may be evicted.
	if exchange(t, listen(t), r, initiation('y')) != nil {
		t.Error("a session over the limit was accepted")
	}
	if exchange(t, peer, r, []byte{4, 0, 0, 'y'}) == nil {
		t.Error("an answered session was evicted")
	}
}

func TestPublishesChangesAndRetries(t *testing.T) {
	var port atomic.Int32
	port.Store(40640)
	calls := make(chan netip.AddrPort, 100)
	var failed atomic.Bool
	start(t, func(c *Config) {
		c.STUNServer = fakeSTUN(t, &port)
		c.Publish = func(_ context.Context, a netip.AddrPort) error {
			calls <- a
			if failed.CompareAndSwap(false, true) {
				return errors.New("no")
			}
			return nil
		}
	})
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-calls:
			if got.String() != want {
				t.Errorf("published %s, want %s", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s was not published", want)
		}
	}
	expect("192.0.2.1:40640") // fails
	expect("192.0.2.1:40640") // retried
	time.Sleep(100 * time.Millisecond)
	if len(calls) != 0 {
		t.Error("published again without a change")
	}
	port.Store(56460)
	expect("192.0.2.1:56460")
}

func TestBindsToAnInterface(t *testing.T) {
	cfg := NewDefaultConfig()
	cfg.Target = "127.0.0.1:1"
	cfg.Interface = "no-such-device"
	if _, err := New(cfg, "127.0.0.1:0"); err == nil {
		t.Error("a missing interface was ignored")
	}
	r := start(t, func(c *Config) { c.Interface = "lo" })
	if exchange(t, listen(t), r, initiation(1)) == nil {
		t.Error("no answer over the interface")
	}
}
