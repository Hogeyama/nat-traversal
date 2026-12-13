#!/usr/bin/env bash
# Build the app and put it on the Raspberry Pi, where installed copies find it.
#
#   nix develop .#android -c android/publish.sh [HOST]
#
# The version is the current time. The wake page (nix-config, raspi/wake)
# serves the newest file in /srv/natts-app.
set -euo pipefail
host=${1:-raspi}
cd "$(dirname "$0")"
now=$(date +%s)
code=$((now / 60))
gradle --console=plain -q :scala:test :app:assembleRelease \
  -PappVersionCode="$code" -PappVersionName="$(date -d "@$now" '+%Y-%m-%d %H:%M')"
# Under another name until it is complete, then in one step; the previous
# version stays until the new one is there.
ssh "$host" 'sudo install -d -m 755 -o "$(id -un)" /srv/natts-app && cat > /srv/natts-app/upload.part' \
  < app/build/outputs/apk/release/app-release.apk
# shellcheck disable=SC2029  # $code is expanded here on purpose
ssh "$host" "cd /srv/natts-app && chmod 644 upload.part && mv upload.part natts-$code.apk &&
  find . -name 'natts-*.apk' ! -name 'natts-$code.apk' -delete && ls -l"
