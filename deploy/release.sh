#!/usr/bin/env bash
# Everyday release on the server: git pull, build the frontend, build and install the backend, restart.
# Leaves nginx and HTTPS alone (first-time setup is deploy/install.sh).
#
#   bash deploy/release.sh        (run as your normal user, not with sudo: Node comes from your nvm)
#   APP_DIR  install location (default: /opt/whatsapp)
set -euo pipefail

REPO=$(cd "$(dirname "$0")/.." && pwd)
APP_DIR=${APP_DIR:-/opt/whatsapp}
[ "$(id -u)" != 0 ] || { echo "run without sudo: bash deploy/release.sh"; exit 1; }

echo "==> git pull"
git -C "$REPO" pull --ff-only

echo "==> Frontend"
command -v npm >/dev/null || { [ -s "$HOME/.nvm/nvm.sh" ] && . "$HOME/.nvm/nvm.sh"; }
command -v npm >/dev/null || { echo "npm not found"; exit 1; }
(cd "$REPO/web" && npm ci && npm run build)
sudo rm -rf "$APP_DIR/web"
sudo cp -r "$REPO/web/dist" "$APP_DIR/web"
sudo chmod -R a+rX "$APP_DIR/web"

echo "==> Backend"
NOPULL=1 bash "$REPO/deploy/backend.sh"
