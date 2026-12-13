# natts

Reach a WireGuard server at home that has no public address of its own.

natts runs next to WireGuard. It finds out which public address and port the NAT
gives it, and publishes them in DNS. An Android app looks them up and connects
directly, with no server of yours in between.

This is a personal project, built for my own setup.

## Requirements

- A **full-cone NAT** in front of natts, one that lets anybody in through a port
  once it is open. The client may be behind any kind of NAT.
- A domain on Cloudflare, and an API token that may edit its DNS.

Give natts a DNS name of its own: it overwrites the A and TXT records there.

## Build

```bash
nix build          # or: go build ./cmd/natts
nix build .#arm64  # for a Raspberry Pi
```

## Run

```bash
export CF_API_TOKEN=... TARGET_FQDN=wg.example.com
natts
```

natts listens on UDP port 30000, which the firewall has to let in, and expects
WireGuard on 127.0.0.1:51820. `natts --help` lists the options to change that.

A service should keep the token in a file instead, and name it in
`CF_API_TOKEN_FILE`.

If the default route does not lead to the NAT, for instance because it leads
into a VPN, name the interface that does: `--interface wlan0` (Linux only).

## How it works

![The Android app reaching WireGuard through natts](docs/wireguard-relay.svg)

1. natts asks a STUN server for its public address and port, every 25 seconds.
   This also keeps the port open.
2. When they change, it writes them to the A record and, as `wg-port=<port>`, to
   the TXT record.
3. The app looks them up when connecting, and again when WireGuard falls silent.
4. The app sends WireGuard packets to that address.
5. The NAT passes them to the socket that asked in step 1, so natts listens on
   that same socket.
6. natts hands them to WireGuard. They stay encrypted on the way; natts cannot
   read them.

## Android app

The official WireGuard app cannot read a port from DNS, so `android/` has one
that can. It takes the DNS name and an ordinary WireGuard configuration, whose
`Endpoint` it ignores. The part of its screen that wakes a PC only works in my
home network.

```bash
nix develop .#android
cd android && gradle :app:assembleRelease
```

The first build creates a signing key in `android/.android/`, which git ignores.
Keep it: Android only updates an app that is signed with the same key.
