// Command natts makes a WireGuard server behind a full-cone NAT reachable.
package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"syscall"

	"github.com/Hogeyama/ddns-updater/internal/dns"
	"github.com/Hogeyama/ddns-updater/internal/relay"
)

func main() {
	cfg := relay.NewDefaultConfig()
	listen := flag.String("listen", ":30000", "UDP `address` to listen on")
	flag.StringVar(&cfg.Target, "udp-target", cfg.Target, "WireGuard's `address`")
	flag.StringVar(&cfg.STUNServer, "stun-server", cfg.STUNServer, "STUN server's `address`")
	flag.StringVar(&cfg.Interface, "interface", "", "network `interface` towards the NAT, if the default route is not (Linux only)")
	fqdn := flag.String("target-fqdn", os.Getenv("TARGET_FQDN"), "DNS `name` to register, or TARGET_FQDN in the environment")
	flag.Parse()

	// Not a flag: those show up in the process list.
	token := os.Getenv("CF_API_TOKEN")
	if token == "" {
		log.Fatal("CF_API_TOKEN, a Cloudflare API token, must be in the environment")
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
