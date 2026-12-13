# CLAUDE.md

README.md explains what natts does and how the parts fit together.

- `cmd/natts`: flags and wiring
- `internal/relay`: the public UDP socket, STUN, and one session per peer
- `internal/dns`: writes the A and TXT records through Cloudflare's API
- `android/`: the app. `scala/` holds all the code, as a plain JVM module;
  `app/` only packages it

```bash
go test ./...
nix build            # update vendorHash in flake.nix when go.mod changes
nix develop .#android -c gradle -p android :scala:test :app:assembleRelease
nix develop .#android -c android/publish.sh   # hands the app to installed copies
```

The app and `internal/dns` agree on the TXT record, `wg-port=<port>`. Change
both or neither.
