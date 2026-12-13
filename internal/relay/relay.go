// Package relay lets WireGuard be reached through a full-cone NAT.
//
// One UDP socket both asks a STUN server for its public address and receives
// the packets sent to that address, which it passes on to WireGuard. It adds
// no protocol of its own: WireGuard encrypts and authenticates, and stays
// silent towards strangers.
package relay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"time"

	"github.com/pion/stun/v3"
)

type Config struct {
	Target     string // WireGuard's address
	STUNServer string
	// Interface, if set, is the only one the public socket uses, whatever
	// the routing table says. The host's default route may lead elsewhere
	// than to the NAT, for instance into a VPN. Linux only.
	Interface string
	// Publish announces a new public address. It is called again after
	// RetryInterval if it fails.
	Publish func(ctx context.Context, addr netip.AddrPort) error

	// KeepaliveInterval is the time between STUN requests, which also keep
	// the NAT mapping alive.
	KeepaliveInterval time.Duration
	RetryInterval     time.Duration
	// A session that WireGuard has answered ends after SessionTimeout
	// without packets; one it has not answered, ProbeTimeout after it was
	// opened, or earlier if a new peer needs its place.
	SessionTimeout time.Duration
	ProbeTimeout   time.Duration
	MaxSessions    int
	Logger         *slog.Logger
}

func NewDefaultConfig() Config {
	return Config{
		Target:            "127.0.0.1:51820",
		STUNServer:        "stunserver2025.stunprotocol.org:3478",
		KeepaliveInterval: 25 * time.Second,
		RetryInterval:     30 * time.Second,
		SessionTimeout:    5 * time.Minute,
		ProbeTimeout:      10 * time.Second,
		MaxSessions:       64,
		Logger:            slog.Default(),
	}
}

type session struct {
	conn     *net.UDPConn // connected to the target
	lastUsed time.Time    // when it was opened, until answered
	answered bool
}

type Relay struct {
	cfg    Config
	conn   *net.UDPConn
	target *net.UDPAddr

	mu       sync.Mutex
	sessions map[netip.AddrPort]*session
	pending  [stun.TransactionIDSize]byte // of the latest STUN request

	mapped chan netip.AddrPort // the latest public address
}

func New(cfg Config, listenAddr string) (*Relay, error) {
	target, err := net.ResolveUDPAddr("udp4", cfg.Target)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve target: %w", err)
	}
	var lc net.ListenConfig
	if cfg.Interface != "" {
		lc.Control = func(_, _ string, c syscall.RawConn) error {
			var bindErr error
			err := c.Control(func(fd uintptr) {
				bindErr = bindToDevice(int(fd), cfg.Interface)
			})
			return errors.Join(err, bindErr)
		}
	}
	conn, err := lc.ListenPacket(context.Background(), "udp4", listenAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen: %w", err)
	}
	return &Relay{
		cfg:      cfg,
		conn:     conn.(*net.UDPConn),
		target:   target,
		sessions: make(map[netip.AddrPort]*session),
		mapped:   make(chan netip.AddrPort, 1),
	}, nil
}

// LocalAddr is the address the relay listens on.
func (r *Relay) LocalAddr() netip.AddrPort {
	return r.conn.LocalAddr().(*net.UDPAddr).AddrPort()
}

// Run relays packets until ctx is done.
func (r *Relay) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	for _, loop := range []func(context.Context){r.keepalive, r.publish, r.expire} {
		wg.Add(1)
		go func() { defer wg.Done(); loop(ctx) }()
	}
	stop := context.AfterFunc(ctx, func() { r.conn.Close() })
	defer stop()

	err := r.receive()
	cancel()
	r.conn.Close()
	wg.Wait()
	r.drop(func(*session) bool { return true })
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (r *Relay) receive() error {
	buf := make([]byte, 65535)
	for {
		n, from, err := r.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return err
		}
		packet := buf[:n]
		// In a WireGuard message bytes 4 to 7 are a random index. It would have to equal STUN's magic
		// cookie for one to be mistaken; WireGuard then picks another.
		if stun.IsMessage(packet) {
			r.handleSTUN(packet)
			continue
		}
		if s := r.session(from, packet); s != nil {
			// A failure here is a lost packet, which WireGuard handles.
			_, _ = s.conn.Write(packet)
		}
	}
}

// session returns the session for a peer, opening one only for a handshake
// initiation. It returns nil if the packet is to be dropped.
func (r *Relay) session(from netip.AddrPort, packet []byte) *session {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.sessions[from]; ok {
		// Anybody can send packets. Only WireGuard's answer shows that they
		// come from a peer, so until then they do not prolong the session.
		if s.answered {
			s.lastUsed = time.Now()
		}
		return s
	}
	if len(packet) != 148 || packet[0] != 1 {
		return nil
	}
	if len(r.sessions) >= r.cfg.MaxSessions && !r.evict() {
		return nil
	}
	conn, err := net.DialUDP("udp4", nil, r.target)
	if err != nil {
		r.cfg.Logger.Error("failed to open a session", "error", err)
		return nil
	}
	s := &session{conn: conn, lastUsed: time.Now()}
	r.sessions[from] = s
	go r.reply(from, s)
	return s
}

// evict ends the oldest session that WireGuard has not answered, and reports
// whether there was one. WireGuard answers a peer at once, so the oldest is the
// least likely to be a peer's. The caller holds r.mu.
func (r *Relay) evict() bool {
	var oldest netip.AddrPort
	var found *session
	for peer, s := range r.sessions {
		if !s.answered && (found == nil || s.lastUsed.Before(found.lastUsed)) {
			oldest, found = peer, s
		}
	}
	if found == nil {
		return false
	}
	found.conn.Close()
	delete(r.sessions, oldest)
	return true
}

// reply passes WireGuard's packets back to the peer until the session ends.
func (r *Relay) reply(to netip.AddrPort, s *session) {
	buf := make([]byte, 65535)
	for {
		n, err := s.conn.Read(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// Connection refused: WireGuard is not up. The session expires
			// on its own unless it comes back.
			time.Sleep(100 * time.Millisecond)
			continue
		}
		r.mu.Lock()
		first := !s.answered
		s.answered, s.lastUsed = true, time.Now()
		r.mu.Unlock()
		if first {
			r.cfg.Logger.Info("peer connected", "remote_addr", to)
		}
		_, _ = r.conn.WriteToUDPAddrPort(buf[:n], to)
	}
}

func (r *Relay) expire(ctx context.Context) {
	for wait(ctx, min(r.cfg.ProbeTimeout, r.cfg.SessionTimeout)/2) {
		now := time.Now()
		r.drop(func(s *session) bool {
			limit := r.cfg.ProbeTimeout
			if s.answered {
				limit = r.cfg.SessionTimeout
			}
			return now.Sub(s.lastUsed) > limit
		})
	}
}

func (r *Relay) drop(ended func(*session) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for peer, s := range r.sessions {
		if ended(s) {
			s.conn.Close()
			delete(r.sessions, peer)
		}
	}
}

func (r *Relay) keepalive(ctx context.Context) {
	for {
		if err := r.sendSTUN(ctx); err != nil && ctx.Err() == nil {
			r.cfg.Logger.Error("failed to send a STUN request", "error", err)
		}
		if !wait(ctx, r.cfg.KeepaliveInterval) {
			return
		}
	}
}

func (r *Relay) sendSTUN(ctx context.Context) error {
	host, port, err := net.SplitHostPort(r.cfg.STUNServer)
	if err != nil {
		return err
	}
	number, err := net.DefaultResolver.LookupPort(ctx, "udp", port)
	if err != nil {
		return err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return err
	}
	request := stun.MustBuild(stun.TransactionID, stun.BindingRequest)
	r.mu.Lock()
	r.pending = request.TransactionID
	r.mu.Unlock()
	_, err = r.conn.WriteToUDPAddrPort(request.Raw, netip.AddrPortFrom(ips[0].Unmap(), uint16(number)))
	return err
}

func (r *Relay) handleSTUN(packet []byte) {
	response := stun.Message{Raw: append([]byte(nil), packet...)}
	if response.Decode() != nil || response.Type != stun.BindingSuccess {
		return
	}
	// Only the server has seen the transaction ID, so nobody else can move
	// the published address.
	r.mu.Lock()
	expected := response.TransactionID == r.pending
	r.mu.Unlock()
	var addr stun.XORMappedAddress
	if !expected || addr.GetFrom(&response) != nil {
		return
	}
	ip, ok := netip.AddrFromSlice(addr.IP)
	if !ok {
		return
	}
	select { // replace what publish has not taken yet
	case <-r.mapped:
	default:
	}
	r.mapped <- netip.AddrPortFrom(ip.Unmap(), uint16(addr.Port))
}

// publish announces the public address whenever it changes.
func (r *Relay) publish(ctx context.Context) {
	var published netip.AddrPort
	for {
		select {
		case <-ctx.Done():
			return
		case addr := <-r.mapped:
			if addr == published {
				continue
			}
			r.cfg.Logger.Info("public address changed", "from", published, "to", addr)
			if err := r.cfg.Publish(ctx, addr); err != nil {
				// The next STUN response tries again.
				r.cfg.Logger.Error("failed to publish the address", "error", err)
				wait(ctx, r.cfg.RetryInterval)
				continue
			}
			published = addr
		}
	}
}

// wait reports whether d passed before ctx was done.
func wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
