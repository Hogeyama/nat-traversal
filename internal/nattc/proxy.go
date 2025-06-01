package nattc

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/Hogeyama/ddns-updater/internal/dns"
	kcp "github.com/xtaci/kcp-go/v5"
)

// ProxyClient implements ProxyCommand functionality for SSH
type ProxyClient struct {
	targetFQDN string
	config     Config
	logger     *slog.Logger
}

func NewProxyClient(targetFQDN string) *ProxyClient {
	defaultConfig := NewDefaultConfig()
	defaultConfig.TargetFQDN = targetFQDN
	return &ProxyClient{
		targetFQDN: targetFQDN,
		config:     defaultConfig,
		logger:     defaultConfig.Logger,
	}
}

func NewProxyClientWithConfig(cfg Config) *ProxyClient {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &ProxyClient{
		targetFQDN: cfg.TargetFQDN,
		config:     cfg,
		logger:     cfg.Logger,
	}
}

// RunProxy connects to natts and proxies stdin/stdout for SSH ProxyCommand
func (p *ProxyClient) RunProxy(ctx context.Context) error {
	// Resolve target FQDN to get natts IP and port
	targetAddr, err := dns.ResolveTargetWithConfig(ctx, p.targetFQDN, p.config.DNSConfig)
	if err != nil {
		return fmt.Errorf("failed to resolve target: %w", err)
	}

	p.logger.Debug("resolved target", "target_addr", targetAddr)

	// Connect to natts via KCP
	kcpConn, err := kcp.DialWithOptions(targetAddr, nil, p.config.KCPDataShards, p.config.KCPParityShards)
	if err != nil {
		return fmt.Errorf("failed to connect to natts: %w", err)
	}
	defer kcpConn.Close()

	p.logger.Debug("connected to natts", "target_addr", targetAddr)

	// Proxy data between stdin/stdout and KCP connection
	done := make(chan error, 2)

	// Copy from stdin to KCP
	go func() {
		_, err := io.Copy(kcpConn, os.Stdin)
		done <- err
	}()

	// Copy from KCP to stdout
	go func() {
		_, err := io.Copy(os.Stdout, kcpConn)
		done <- err
	}()

	// Wait for either direction to complete
	err = <-done
	if err != nil {
		p.logger.Error("proxy error", "error", err)
	}

	p.logger.Debug("connection closed")
	return err
}

