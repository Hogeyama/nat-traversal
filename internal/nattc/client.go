package nattc

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"

	"github.com/Hogeyama/ddns-updater/internal/dns"
	kcp "github.com/xtaci/kcp-go/v5"
)

type Client struct {
	targetFQDN string
	listener   net.Listener
	config     Config
	logger     *slog.Logger
}

type Config struct {
	TargetFQDN         string
	KCPDataShards      int
	KCPParityShards    int
	DNSConfig          dns.Config
	Logger             *slog.Logger
}

func NewDefaultConfig() Config {
	return Config{
		KCPDataShards:   10,
		KCPParityShards: 3,
		DNSConfig:       dns.DefaultConfig,
		Logger:          slog.Default(),
	}
}

func New(cfg Config) *Client {
	// Apply defaults for unset values
	if cfg.KCPDataShards == 0 {
		cfg.KCPDataShards = 10
	}
	if cfg.KCPParityShards == 0 {
		cfg.KCPParityShards = 3
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	return &Client{
		targetFQDN: cfg.TargetFQDN,
		config:     cfg,
		logger:     cfg.Logger,
	}
}

func (c *Client) Start(ctx context.Context, listenAddr string) error {
	// Start TCP listener
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("failed to start TCP listener: %w", err)
	}
	c.listener = listener

	c.logger.Info("TCP listener started", "listen_addr", listenAddr)
	c.logger.Info("will proxy to target", "target_fqdn", c.targetFQDN)

	// Accept connections
	go c.acceptLoop(ctx)

	return nil
}

func (c *Client) acceptLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		conn, err := c.listener.Accept()
		if err != nil {
			c.logger.Error("failed to accept connection", "error", err)
			continue
		}

		go c.handleConnection(ctx, conn)
	}
}

func (c *Client) handleConnection(ctx context.Context, tcpConn net.Conn) {
	defer tcpConn.Close()

	c.logger.Info("new connection", "remote_addr", tcpConn.RemoteAddr())

	// Resolve target FQDN to get natts IP and port
	targetAddr, err := dns.ResolveTargetWithConfig(ctx, c.targetFQDN, c.config.DNSConfig)
	if err != nil {
		c.logger.Error("failed to resolve target", "error", err)
		return
	}

	c.logger.Debug("resolved target", "target_addr", targetAddr)

	// Connect to natts via KCP
	kcpConn, err := kcp.DialWithOptions(targetAddr, nil, c.config.KCPDataShards, c.config.KCPParityShards)
	if err != nil {
		c.logger.Error("failed to connect to natts", "error", err)
		return
	}
	defer kcpConn.Close()

	c.logger.Debug("connected to natts", "target_addr", targetAddr)

	// Proxy data between TCP and KCP connections
	done := make(chan error, 2)

	go func() {
		_, err := io.Copy(kcpConn, tcpConn)
		done <- err
	}()

	go func() {
		_, err := io.Copy(tcpConn, kcpConn)
		done <- err
	}()

	// Wait for either direction to complete
	err = <-done
	if err != nil {
		c.logger.Error("proxy error", "error", err)
	}

	c.logger.Debug("connection closed")
}


func (c *Client) Close() error {
	if c.listener != nil {
		return c.listener.Close()
	}
	return nil
}

