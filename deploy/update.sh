#!/usr/bin/env bash
# Put the latest code live on the server: git pull, rebuild, install, restart.
#
#   sudo bash deploy/update.sh
#
# Run from the repo checkout on the server. Override the defaults if needed:
#   DOMAIN=other.example.com CERT_EMAIL=you@example.com sudo -E bash deploy/update.sh
set -euo pipefail

DOMAIN=${DOMAIN:-automation.eyevixa.com}
CERT_EMAIL=${CERT_EMAIL:-lahirushirant@gmail.com}   # install.sh needs it to keep HTTPS in the nginx site
REPO=$(cd "$(dirname "$0")/.." && pwd)
[ "$(id -u)" = 0 ] || { echo "run with sudo: sudo bash deploy/update.sh"; exit 1; }

echo "==> git pull"
if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then
  sudo -u "$SUDO_USER" git -C "$REPO" pull --ff-only
else
  git -C "$REPO" pull --ff-only
fi
git -C "$REPO" log -1 --format='    now at %h %s'

bash "$REPO/deploy/install.sh" "$DOMAIN" "$CERT_EMAIL"
