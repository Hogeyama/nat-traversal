package natts

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/Hogeyama/ddns-updater/internal/dns"
	"github.com/Hogeyama/ddns-updater/internal/idleconn"
	"github.com/Hogeyama/ddns-updater/internal/stun"
	kcp "github.com/xtaci/kcp-go/v5"
)

type Server struct {
	cfToken    string
	sshTarget  string
	targetFQDN string
	listener   *kcp.Listener
	config     Config
	logger     *slog.Logger

	// Connection tracking
	connMutex         sync.RWMutex
	activeConns       int
	lastConnTime      time.Time
	localPort         int
	acceptLoopCtx     context.Context
	acceptLoopCancel  context.CancelFunc
}

type Config struct {
	SSHTarget           string
	TargetFQDN          string
	CFToken             string
	KCPDataShards       int
	KCPParityShards     int
	ConnTimeout         time.Duration // idle timeout: a session closes after this long with no traffic
	MonitorInterval     time.Duration
	IdleRestartInterval time.Duration
	STUNConfig          stun.Config
	DNSConfig           dns.Config
	Logger              *slog.Logger
}

func NewDefaultConfig() Config {
	return Config{
		KCPDataShards:       10,
		KCPParityShards:     3,
		ConnTimeout:         5 * time.Minute,
		MonitorInterval:     30 * time.Second,
		IdleRestartInterval: 5 * time.Minute,
		STUNConfig:          stun.DefaultConfig,
		DNSConfig:           dns.DefaultConfig,
		Logger:              slog.Default(),
	}
}

func New(cfg Config) (*Server, error) {
	// Apply defaults for unset values
	if cfg.KCPDataShards == 0 {
		cfg.KCPDataShards = 10
	}
	if cfg.KCPParityShards == 0 {
		cfg.KCPParityShards = 3
	}
	if cfg.ConnTimeout == 0 {
		cfg.ConnTimeout = 5 * time.Minute
	}
	if cfg.MonitorInterval == 0 {
		cfg.MonitorInterval = 30 * time.Second
	}
	if cfg.IdleRestartInterval == 0 {
		cfg.IdleRestartInterval = 5 * time.Minute
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	return &Server{
		cfToken:      cfg.CFToken,
		sshTarget:    cfg.SSHTarget,
		targetFQDN:   cfg.TargetFQDN,
		config:       cfg,
		logger:       cfg.Logger,
		lastConnTime: time.Now(),
	}, nil
}

func (s *Server) Start(ctx context.Context, listenAddr string) error {
	// Determine local port and perform STUN discovery/DNS registration
	localPort, actualListenAddr, err := s.setupNetworking(ctx, listenAddr)
	if err != nil {
		return err
	}

	// Start KCP listener
	if err := s.startKCPListener(actualListenAddr); err != nil {
		return err
	}

	s.localPort = localPort

	// Start background services
	s.startBackgroundServices(ctx)

	return nil
}

func (s *Server) setupNetworking(ctx context.Context, listenAddr string) (int, string, error) {
	if listenAddr == ":0" {
		return s.setupDynamicPort(ctx)
	} else {
		return s.setupStaticPort(ctx, listenAddr)
	}
}

func (s *Server) setupDynamicPort(ctx context.Context) (int, string, error) {
	// For port 0, we need to discover first, then bind to that port
	externalIP, externalPort, err := stun.GetIPv4AndAvailablePortWithConfig(s.config.STUNConfig)
	if err != nil {
		return 0, "", fmt.Errorf("failed to discover external IP and port: %w", err)
	}
	s.logger.Info("discovered external IP and port", "ip", externalIP, "port", externalPort)
	
	// Update DNS records first
	if err := dns.UpdateRecordsWithConfig(ctx, s.cfToken, s.targetFQDN, externalIP, externalPort, s.config.DNSConfig); err != nil {
		return 0, "", fmt.Errorf("failed to update DNS records: %w", err)
	}
	s.logger.Info("DNS records updated", "fqdn", s.targetFQDN)
	
	// Use the discovered port for KCP listener
	listenAddr := fmt.Sprintf(":%d", externalPort)
	return externalPort, listenAddr, nil
}

func (s *Server) setupStaticPort(ctx context.Context, listenAddr string) (int, string, error) {
	// Parse specific port from listenAddr
	_, portStr, err := net.SplitHostPort("localhost" + listenAddr)
	if err != nil {
		return 0, "", fmt.Errorf("failed to parse listen address: %w", err)
	}
	port, err := net.LookupPort("udp", portStr)
	if err != nil {
		return 0, "", fmt.Errorf("failed to parse port: %w", err)
	}
	
	// Discover external IP and port via STUN using the specified port
	if err := s.discoverAndRegister(ctx, port); err != nil {
		return 0, "", fmt.Errorf("failed to discover and register: %w", err)
	}
	
	return port, listenAddr, nil
}

func (s *Server) startKCPListener(listenAddr string) error {
	// Start KCP listener on the determined port
	listener, err := kcp.ListenWithOptions(listenAddr, nil, s.config.KCPDataShards, s.config.KCPParityShards)
	if err != nil {
		return fmt.Errorf("failed to start KCP listener: %w", err)
	}
	s.listener = listener

	actualAddr := listener.Addr().(*net.UDPAddr)
	s.logger.Info("KCP listener started", "listen_addr", listenAddr, "actual_port", actualAddr.Port)
	
	return nil
}

func (s *Server) startBackgroundServices(ctx context.Context) {
	// Start connection monitoring
	go s.connectionMonitor(ctx)

	// Start accept loop
	s.startAcceptLoop(ctx)
}

func (s *Server) discoverAndRegister(ctx context.Context, localPort int) error {
	// Discover external IP and port via STUN using the same port as KCP listener
	externalIP, externalPort, err := stun.GetIPv4FromLocalPortWithConfig(localPort, s.config.STUNConfig)
	if err != nil {
		return fmt.Errorf("failed to discover external IP and port: %w", err)
	}

	s.logger.Info("discovered external IP and port", "ip", externalIP, "port", externalPort, "local_port", localPort)

	// Update DNS records
	if err := dns.UpdateRecordsWithConfig(ctx, s.cfToken, s.targetFQDN, externalIP, externalPort, s.config.DNSConfig); err != nil {
		return fmt.Errorf("failed to update DNS records: %w", err)
	}

	s.logger.Info("DNS records updated", "fqdn", s.targetFQDN)
	return nil
}

func (s *Server) startAcceptLoop(ctx context.Context) {
	// Cancel any existing accept loop
	if s.acceptLoopCancel != nil {
		s.acceptLoopCancel()
	}
	
	// Create new context for accept loop derived from server context
	s.acceptLoopCtx, s.acceptLoopCancel = context.WithCancel(ctx)
	
	// Start accept loop
	go s.acceptLoop(s.acceptLoopCtx)
}

func (s *Server) stopAcceptLoop() {
	if s.acceptLoopCancel != nil {
		s.acceptLoopCancel()
		s.acceptLoopCancel = nil
	}
}

func (s *Server) acceptLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Check if listener is available
		if s.listener == nil {
			return
		}

		conn, err := s.listener.AcceptKCP()
		if err != nil {
			// If listener is closed, exit gracefully
			select {
			case <-ctx.Done():
				return
			default:
				s.logger.Error("failed to accept connection", "error", err)
				return
			}
		}

		go s.handleConnection(conn)
	}
}

func (s *Server) handleConnection(kcpConn *kcp.UDPSession) {
	defer kcpConn.Close()

	s.logger.Info("new connection", "remote_addr", kcpConn.RemoteAddr())

	// Close the session once it has been idle for ConnTimeout. KCP has no
	// liveness detection of its own, so without this a vanished peer would
	// keep the session and its SSH connection open forever.
	idleKCP := idleconn.New(kcpConn, s.config.ConnTimeout)

	// Track connection start
	s.connMutex.Lock()
	s.activeConns++
	connCount := s.activeConns
	s.connMutex.Unlock()

	s.logger.Debug("connection tracking", "active_connections", connCount)

	// Track connection end
	defer func() {
		s.connMutex.Lock()
		s.activeConns--
		s.lastConnTime = time.Now()
		connCount := s.activeConns
		s.connMutex.Unlock()
		s.logger.Debug("connection closed", "active_connections", connCount)
	}()

	// Connect to local SSH server
	sshConn, err := net.DialTimeout("tcp", s.sshTarget, 10*time.Second)
	if err != nil {
		s.logger.Error("failed to connect to SSH server", "error", err)
		return
	}
	defer sshConn.Close()

	s.logger.Debug("connected to SSH server", "target", s.sshTarget)

	// Proxy data between KCP and SSH connections
	done := make(chan error, 2)

	go func() {
		_, err := io.Copy(sshConn, idleKCP)
		done <- err
	}()

	go func() {
		_, err := io.Copy(idleKCP, sshConn)
		done <- err
	}()

	// Wait for either direction to complete
	err = <-done
	if err != nil {
		s.logger.Error("proxy error", "error", err)
	}
}

func (s *Server) connectionMonitor(ctx context.Context) {
	ticker := time.NewTicker(s.config.MonitorInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.connMutex.RLock()
			activeConns := s.activeConns
			lastConnTime := s.lastConnTime
			s.connMutex.RUnlock()

			// If no active connections and it's been specified interval since last connection
			if activeConns == 0 && time.Since(lastConnTime) > s.config.IdleRestartInterval {
				s.logger.Info("restarting STUN discovery due to idle timeout", "idle_duration", time.Since(lastConnTime))

				// Stop accept loop to prevent panic
				s.stopAcceptLoop()

				// Close current listener to free up the port
				if s.listener != nil {
					s.listener.Close()
					s.listener = nil
				}

				// Restart STUN discovery and DNS registration
				if err := s.discoverAndRegister(ctx, s.localPort); err != nil {
					s.logger.Error("failed to restart STUN discovery", "error", err)
				} else {
					s.logger.Info("STUN discovery completed")
				}

				// Restart KCP listener on the same port
				listenAddr := fmt.Sprintf(":%d", s.localPort)
				listener, err := kcp.ListenWithOptions(listenAddr, nil, s.config.KCPDataShards, s.config.KCPParityShards)
				if err != nil {
					s.logger.Error("failed to restart KCP listener", "error", err)
				} else {
					s.listener = listener
					s.logger.Info("KCP listener restarted", "listen_addr", listenAddr)
					
					// Restart accept loop
					s.startAcceptLoop(ctx)
				}

				// Update last connection time to prevent immediate re-trigger
				s.connMutex.Lock()
				s.lastConnTime = time.Now()
				s.connMutex.Unlock()
			}
		}
	}
}

func (s *Server) Close() error {
	// Stop accept loop first
	s.stopAcceptLoop()
	
	// Then close listener
	if s.listener != nil {
		return s.listener.Close()
	}
	return nil
}

