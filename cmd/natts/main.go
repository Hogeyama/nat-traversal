// Command natts makes a WireGuard server behind a full-cone NAT reachable.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Hogeyama/nat-traversal/internal/dns"
	"github.com/Hogeyama/nat-traversal/internal/relay"
)

func main() {
	cfg := relay.NewDefaultConfig()
	listen := flag.String("listen", ":30000", "UDP `address` to listen on")
	flag.StringVar(&cfg.Target, "udp-target", cfg.Target, "WireGuard's `address`")
	flag.StringVar(&cfg.STUNServer, "stun-server", cfg.STUNServer, "STUN server's `address`")
	flag.StringVar(&cfg.Interface, "interface", "", "network `interface` towards the NAT, if the default route is not (Linux only)")
	fqdn := flag.String("target-fqdn", os.Getenv("TARGET_FQDN"), "DNS `name` to register, or TARGET_FQDN in the environment")
	flag.Parse()

	token, err := apiToken()
	if err != nil {
		log.Fatal(err)
	}
	if *fqdn == "" {
		log.Fatal("--target-fqdn or TARGET_FQDN is required")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg.Logger = logger
	cfg.Publish = func(ctx context.Context, addr netip.AddrPort) error {
		return dns.UpdateRecords(ctx, token, *fqdn, addr.Addr().String(), int(addr.Port()))
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	r, err := relay.New(cfg, *listen)
	if err != nil {
		log.Fatal(err)
	}
	logger.Info("relaying UDP", "listen_addr", *listen, "target", cfg.Target, "fqdn", *fqdn)
	if err := r.Run(ctx); err != nil {
		log.Fatal(err)
	}
}

// apiToken returns the Cloudflare API token. There is no flag for it, because
// flags show up in the process list.
func apiToken() (string, error) {
	token, file := os.Getenv("CF_API_TOKEN"), os.Getenv("CF_API_TOKEN_FILE")
	switch {
	case token != "" && file != "":
		return "", errors.New("set only one of CF_API_TOKEN and CF_API_TOKEN_FILE")
	case token != "":
		return token, nil
	case file == "":
		return "", errors.New("CF_API_TOKEN_FILE or CF_API_TOKEN must hold a Cloudflare API token")
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("failed to read CF_API_TOKEN_FILE: %w", err)
	}
	token = strings.TrimSpace(string(content))
	if token == "" {
		return "", fmt.Errorf("CF_API_TOKEN_FILE: %s is empty", file)
	}
	return token, nil
}
