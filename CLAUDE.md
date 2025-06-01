# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a Go-based NAT traversal system for SSH connections using Cloudflare DNS for service discovery. The system provides a complete NAT traversal solution using reliable UDP (KCP) proxies.

### Current Components

- **DDNS updater** that automatically updates Cloudflare DNS records with public IP/port via STUN
- **natts** (NAT Traversal TCP Server) - KCP-based UDP-to-TCP proxy server for SSH connections
- **nattc** (NAT Traversal TCP Client) - KCP-based TCP-to-UDP proxy client for SSH connections
- Complete SSH NAT traversal solution using reliable UDP (KCP) tunneling

## Current Architecture

The codebase follows a simple package-based structure:

### Core Components

- `cmd/natts/main.go` - NAT Traversal TCP Server entry point
- `cmd/nattc/main.go` - NAT Traversal TCP Client entry point

### Internal Packages

- `internal/stun/ipv4.go` - STUN client for IP/port discovery via TCP connection to STUN server
- `internal/dns/updater.go` - Cloudflare DNS API client for updating A and TXT records
- `internal/dns/resolver.go` - DNS resolver for finding natts server IP/port from FQDN and TXT records
- `internal/natts/server.go` - KCP-based UDP-to-TCP proxy server implementation
- `internal/nattc/client.go` - KCP-based TCP-to-UDP proxy client implementation (server mode)
- `internal/nattc/proxy.go` - KCP-based proxy client for SSH ProxyCommand mode

### Workflows

- **natts**: KCP listener → STUN discovery → DNS registration → SSH proxy
- **nattc (Server Mode)**: TCP listener → DNS resolution → KCP connection → SSH proxy
- **nattc (ProxyCommand Mode)**: stdin/stdout ↔ DNS resolution → KCP connection → SSH proxy

## Build and Development Commands

```bash
# Build the application (using Nix flake)
nix build

# Build for ARM64
nix build .#arm64

# Enter development shell
nix develop

# Build manually with Go (within dev shell)
go build -o natts ./cmd/natts
go build -o nattc ./cmd/nattc

# Run tests
go test ./...

# Run end-to-end tests (run after any modifications)
(source .envrc.local && ./test-e2e.sh)

# Run applications (require environment variables)
./natts         # NAT traversal server (NAT内で実行)
./nattc         # NAT traversal client (外部ホストで実行)
```

## Dependencies and External Services

- `github.com/cloudflare/cloudflare-go` - Cloudflare API client
- `github.com/pion/stun` - STUN protocol implementation
- `github.com/xtaci/kcp-go/v5` - KCP (reliable UDP) library for secure, ordered UDP transmission
- **Cloudflare account** with API token having DNS edit permissions
- **Domain managed by Cloudflare** for DNS record updates
- **STUN server access** for NAT traversal (uses public STUN servers)

The project uses Go modules and Nix flakes for dependency management and reproducible builds.

## Configuration System

The application now supports comprehensive configuration through structured Config types:

### STUN Configuration (`internal/stun`)
- `STUNServer`: STUN server address (default: "stunserver2025.stunprotocol.org:3478")
- `Timeout`: Connection timeout for STUN operations (default: 5 seconds)

### DNS Configuration (`internal/dns`)
- `TXTRecordPrefix`: Prefix for TXT records storing port information (default: "kcp-port")

### natts Server Configuration (`internal/natts`)
- `KCPDataShards`: KCP data shards for error correction (default: 10)
- `KCPParityShards`: KCP parity shards for error correction (default: 3)  
- `ConnTimeout`: Connection timeout for KCP sessions (default: 5 minutes)
- `MonitorInterval`: Interval for connection monitoring (default: 30 seconds)
- `IdleRestartInterval`: Idle time before restarting STUN discovery (default: 5 minutes)
- `Logger`: Structured logger instance (default: slog.Default())

### nattc Client Configuration (`internal/nattc`)
- `KCPDataShards`: KCP data shards for error correction (default: 10)
- `KCPParityShards`: KCP parity shards for error correction (default: 3)
- `Logger`: Structured logger instance (default: slog.Default())

All configuration has sensible defaults and can be customized for different environments.

## Logging System

The application uses Go's built-in `log/slog` package for structured logging:

### Log Levels
- **Info**: General operational information (startup, connections, DNS updates)
- **Debug**: Detailed debugging information (connection details, resolution steps)
- **Error**: Error conditions that need attention (connection failures, DNS errors)

### Structured Fields
Logs include structured key-value pairs for better analysis:
- `ip`, `port`: Network addresses
- `remote_addr`, `target_addr`: Connection endpoints  
- `fqdn`, `target_fqdn`: Domain names
- `error`: Error details
- `active_connections`: Connection count tracking
- `listen_addr`: Server listening addresses

### Configuration
Logger instances are configurable per component and default to text output with Info level.
Both natts and nattc main applications initialize loggers with appropriate handlers.

## Development Roadmap

### Completed ✅

- [x] Design UDP-to-TCP proxy server (natts) architecture and interface
- [x] Design TCP-to-UDP proxy client (nattc) architecture and interface
- [x] Implement UDP-to-TCP proxy server (natts) using KCP for reliable UDP
- [x] Implement TCP-to-UDP proxy client (nattc) using KCP for reliable UDP
- [x] Integrate STUN IP/port discovery into natts for self-registration
- [x] Integrate Cloudflare DNS registration into natts using existing dns package
- [x] Add command-line interface and configuration for natts and nattc
- [x] Add error handling and logging to both proxy components
- [x] Update build system to include both natts and nattc binaries
- [x] Update documentation to explain the new proxy architecture and usage
- [x] Fix internal/dns/updater.go to create new DNS records when they don't exist instead of erroring
- [x] Add DNS resolver functionality for nattc to find natts server via DNS
- [x] Add end-to-end testing script for complete workflow validation
- [x] Externalize hardcoded configuration values (STUN server, TXT record prefix, KCP parameters)
- [x] Fix TXT record double-quoting issue and verify proper cloudflare-go library usage
- [x] Refactor natts.Server.Start method complexity (responsibility separation, method splitting)
- [x] Improve STUN error handling (properly handle SetDeadline errors)
- [x] Introduce structured logging (log/slog) with configurable levels and structured output

### TODO

#### Architecture Improvements

**Medium Priority:**

- [ ] Fix context usage (use passed ctx instead of context.Background() in DNS operations)
- [ ] Implement graceful shutdown for active connections in natts server
- [ ] Deduplicate code between nattc/client.go and nattc/proxy.go into common helper functions

**Low Priority:**

- [ ] Optimize Cloudflare API client reuse (avoid repeated initialization)
- [ ] Improve testability through interface abstraction (Cloudflare API, STUN, KCP mocking)
