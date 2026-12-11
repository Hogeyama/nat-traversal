#!/usr/bin/env bash
set -euo pipefail

# Configuration
: "${TEST_USER:?}"
: "${TEST_HOST:?}"
: "${TEST_SSH_KEY:?}"
: "${TARGET_FQDN:?}"
TARGET_USER="${TARGET_USER:-$(id -un)}"
NATTS_PORT="${NATTS_PORT:-30000}"

echo "Building project..."
nix build

echo "Copying nattc to testing host..."
# Earlier runs that hung leave their ssh and nattc behind on the test host,
# still retrying their old endpoint. Match by process name: a pattern match
# (-f) would also hit the remote shell running this very command.
ssh -i "$TEST_SSH_KEY" "$TEST_USER@$TEST_HOST" 'pkill -x nattc; rm -f /tmp/nattc' >/dev/null || true
scp -i "$TEST_SSH_KEY" ./result/bin/nattc "$TEST_USER@$TEST_HOST:/tmp/nattc"

# Cleanup function
cleanup() {
  echo "Cleaning up..."
  if [ -n "${NATTS_PID:-}" ]; then
    kill $NATTS_PID 2>/dev/null || true
    wait $NATTS_PID 2>/dev/null || true
  fi
  rm -f "${NATTS_LOG:-}"
}

# Set trap for cleanup
trap cleanup EXIT INT TERM

# What resolvers may still have cached from before this run.
dns_before="$(dig +short A "$TARGET_FQDN" @1.1.1.1) $(dig +short TXT "$TARGET_FQDN" @1.1.1.1 | tr -d '"')"

echo "Starting natts server locally..."
NATTS_LOG=$(mktemp)
./result/bin/natts --listen ":$NATTS_PORT" > >(tee "$NATTS_LOG") 2>&1 &
NATTS_PID=$!

# Wait until natts has registered itself in DNS.
for _ in $(seq 30); do
  grep -q 'DNS records updated' "$NATTS_LOG" && break
  kill -0 "$NATTS_PID" 2>/dev/null || { echo "❌ natts exited during startup"; exit 1; }
  sleep 1
done
grep -q 'DNS records updated' "$NATTS_LOG" || { echo "❌ natts did not register in DNS"; exit 1; }

# If the registered address or port differs from what was published before,
# the test host's resolver may still hand out the old one, and nattc would
# wait forever on a dead endpoint. Let the cached records (TTL 60 s) expire.
registered=$(grep -oE 'ip=[0-9.]+ port=[0-9]+' "$NATTS_LOG" | head -1 | sed -E 's/ip=([0-9.]+) port=([0-9]+)/\1 kcp-port=\2/')
if [ "$registered" != "$dns_before" ]; then
  echo "DNS changed ('$dns_before' -> '$registered'); waiting 65 s for cached records to expire..."
  sleep 65
fi

echo "Testing SSH connection through NAT traversal..."
# timeout on the remote side too: killing the local ssh does not stop the
# remote one, and a hung nattc would otherwise stay there.
RESULT=$(ssh -i "$TEST_SSH_KEY" "$TEST_USER@$TEST_HOST" \
  timeout 60 ssh -o ProxyCommand="'/tmp/nattc --proxy --target $TARGET_FQDN'" \
  "$TARGET_USER@$TARGET_FQDN" \
  echo OK)

# Give a moment for connections to close gracefully
sleep 1

echo "SSH command result: $RESULT"
if [ "$RESULT" = "OK" ]; then
  echo "✅ Test completed successfully!"
else
  echo "❌ Test failed - expected 'OK', got: '$RESULT'"
  exit 1
fi
