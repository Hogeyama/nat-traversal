package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Hogeyama/ddns-updater/internal/nattc"
)

func main() {
	var (
		listenAddr  = flag.String("listen", ":10022", "Address to listen on for SSH connections (server mode)")
		targetFQDN  = flag.String("target", "", "Target FQDN to connect to (natts server)")
		proxyMode   = flag.Bool("proxy", false, "Run in ProxyCommand mode (stdin/stdout)")
	)
	// Custom usage function
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  --listen string\n")
		fmt.Fprintf(os.Stderr, "    \tAddress to listen on for SSH connections (server mode) (default \":10022\")\n")
		fmt.Fprintf(os.Stderr, "  --proxy\n")
		fmt.Fprintf(os.Stderr, "    \tRun in ProxyCommand mode (stdin/stdout)\n")
		fmt.Fprintf(os.Stderr, "  --target string\n")
		fmt.Fprintf(os.Stderr, "    \tTarget FQDN to connect to (natts server)\n")
	}
	flag.Parse()

	// Get target FQDN from environment if not provided via flag
	if *targetFQDN == "" {
		*targetFQDN = os.Getenv("TARGET_FQDN")
	}

	if *targetFQDN == "" {
		log.Fatal("TARGET_FQDN is required (via -target flag or TARGET_FQDN environment variable)")
	}

	// Setup structured logging
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if *proxyMode {
		// ProxyCommand mode: proxy stdin/stdout
		proxyClient := nattc.NewProxyClient(*targetFQDN)
		if err := proxyClient.RunProxy(context.Background()); err != nil {
			log.Fatalf("Proxy failed: %v", err)
		}
		return
	}

	// Server mode: TCP listener
	// Create client with default configuration
	config := nattc.NewDefaultConfig()
	config.TargetFQDN = *targetFQDN
	config.Logger = logger

	client := nattc.New(config)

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

	// Start client
	logger.Info("starting nattc client", "listen_addr", *listenAddr, "target_fqdn", *targetFQDN)
	logger.Info("usage info", "ssh_command", fmt.Sprintf("ssh -p %s localhost", (*listenAddr)[1:]))

	if err := client.Start(ctx, *listenAddr); err != nil {
		log.Fatalf("Failed to start client: %v", err)
	}

	// Wait for shutdown
	<-ctx.Done()
	logger.Info("shutting down")

	if err := client.Close(); err != nil {
		logger.Error("error closing client", "error", err)
	}

	logger.Info("client stopped")
}