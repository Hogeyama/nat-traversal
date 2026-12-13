package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"syscall"

	"github.com/Hogeyama/ddns-updater/internal/dns"
	"github.com/Hogeyama/ddns-updater/internal/natts"
	"github.com/Hogeyama/ddns-updater/internal/relay"
	"github.com/Hogeyama/ddns-updater/internal/stun"
)

func main() {
	var (
		sshTarget  = flag.String("ssh-target", "127.0.0.1:22", "SSH server to proxy to")
		listenAddr = flag.String("listen", ":30000", "Address to listen on (e.g., :03000)")
		targetFQDN = flag.String("target-fqdn", "", "FQDN to register in DNS")
		cfToken    = flag.String("cf-token", "", "Cloudflare API token")
		udpTarget  = flag.String("udp-target", "", "Relay UDP to this WireGuard address instead of SSH")
		stunServer = flag.String("stun-server", stun.DefaultConfig.STUNServer, "STUN server for --udp-target")
		iface      = flag.String("interface", "", "Network interface towards the NAT for --udp-target")
	)
	// Custom usage function
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  --cf-token string\n")
		fmt.Fprintf(os.Stderr, "    \tCloudflare API token\n")
		fmt.Fprintf(os.Stderr, "  --listen string\n")
		fmt.Fprintf(os.Stderr, "    \tAddress to listen on (e.g., :30000) (default \":30000\")\n")
		fmt.Fprintf(os.Stderr, "  --ssh-target string\n")
		fmt.Fprintf(os.Stderr, "    \tSSH server to proxy to (default \"127.0.0.1:22\")\n")
		fmt.Fprintf(os.Stderr, "  --target-fqdn string\n")
		fmt.Fprintf(os.Stderr, "    \tFQDN to register in DNS\n")
		fmt.Fprintf(os.Stderr, "  --udp-target string\n")
		fmt.Fprintf(os.Stderr, "    \tRelay UDP to this WireGuard address instead of SSH (e.g., 127.0.0.1:51820)\n")
		fmt.Fprintf(os.Stderr, "  --stun-server string\n")
		fmt.Fprintf(os.Stderr, "    \tSTUN server for --udp-target (default \"%s\")\n", stun.DefaultConfig.STUNServer)
		fmt.Fprintf(os.Stderr, "  --interface string\n")
		fmt.Fprintf(os.Stderr, "    \tNetwork interface towards the NAT for --udp-target, if the default route is not\n")
	}
	flag.Parse()

	// Get values from environment if not provided via flags
	if *cfToken == "" {
		*cfToken = os.Getenv("CF_API_TOKEN")
	}
	if *targetFQDN == "" {
		*targetFQDN = os.Getenv("TARGET_FQDN")
	}

	if *cfToken == "" {
		log.Fatal("CF_API_TOKEN is required (via flag or environment variable)")
	}
	if *targetFQDN == "" {
		log.Fatal("TARGET_FQDN is required (via flag or environment variable)")
	}

	// Setup structured logging
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if *udpTarget != "" {
		if err := relayUDP(logger, *listenAddr, *udpTarget, *stunServer, *iface, *targetFQDN, *cfToken); err != nil {
			log.Fatalf("Relay failed: %v", err)
		}
		return
	}

	// Create server with default configuration
	config := natts.NewDefaultConfig()
	config.SSHTarget = *sshTarget
	config.TargetFQDN = *targetFQDN
	config.CFToken = *cfToken
	config.Logger = logger

	server, err := natts.New(config)
	if err != nil {
		log.Fatalf("Failed to create natts server: %v", err)
	}

	// Setup context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		logger.Info("received shutdown signal")
		cancel()
	}()

	// Start server
	logger.Info("starting natts server", "ssh_target", *sshTarget, "target_fqdn", *targetFQDN, "listen_addr", *listenAddr)

	if err := server.Start(ctx, *listenAddr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}

	// Wait for shutdown
	<-ctx.Done()
	logger.Info("shutting down")

	if err := server.Close(); err != nil {
		logger.Error("error closing server", "error", err)
	}

	logger.Info("server stopped")
}

// relayUDP runs natts in front of WireGuard until a signal arrives.
func relayUDP(logger *slog.Logger, listenAddr, target, stunServer, iface, fqdn, token string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// A prefix of its own, so that nattc never mistakes this for a KCP port.
	records := dns.Config{TXTRecordPrefix: "wg-port"}
	cfg := relay.NewDefaultConfig()
	cfg.Target = target
	cfg.STUNServer = stunServer
	cfg.Interface = iface
	cfg.Logger = logger
	cfg.Publish = func(ctx context.Context, addr netip.AddrPort) error {
		return dns.UpdateRecordsWithConfig(ctx, token, fqdn, addr.Addr().String(), int(addr.Port()), records)
	}
	r, err := relay.New(cfg, listenAddr)
	if err != nil {
		return err
	}
	logger.Info("relaying UDP", "listen_addr", listenAddr, "target", target, "fqdn", fqdn)
	return r.Run(ctx)
}
