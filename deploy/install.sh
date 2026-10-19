#!/usr/bin/env bash
# One-shot install on the server itself: build, install, nginx, systemd, HTTPS. Safe to re-run
# (re-running is also how you update after a `git pull`).
#
#   sudo bash deploy/install.sh <domain> [cert-email]
#
# Run from a checkout of this repo on the server. Needs a filled-in .env.production
# (or .env) in the repo root; the database must already exist (see create-db.sh).
# Builds with Go and Node when they're installed; otherwise uses prebuilt
# bin/server-linux-<arch> and web/dist from `make build-prod`.
#
#   APP_DIR  install location (default: /opt/whatsapp)
set -euo pipefail

DOMAIN=${1:-}
CERT_EMAIL=${2:-}
[ -n "$DOMAIN" ] || { echo "usage: sudo bash deploy/install.sh <domain> [cert-email]"; exit 1; }
[ "$(id -u)" = 0 ] || { echo "run with sudo"; exit 1; }

REPO=$(cd "$(dirname "$0")/.." && pwd)
APP_DIR=${APP_DIR:-/opt/whatsapp}
BUILD_USER=${SUDO_USER:-root}
export PATH=$PATH:/usr/local/go/bin

ENV_SRC=$REPO/.env.production
[ -f "$ENV_SRC" ] || ENV_SRC=$REPO/.env
[ -f "$ENV_SRC" ] || { echo "no .env.production or .env in $REPO — copy .env.example and fill it in"; exit 1; }
API_PORT=$(sed -n 's/^PORT=//p' "$ENV_SRC" | tail -n1)
API_PORT=${API_PORT:-8090}

case $(uname -m) in
  x86_64) ARCH=amd64 ;;
  aarch64 | arm64) ARCH=arm64 ;;
  *) echo "unsupported CPU: $(uname -m)"; exit 1 ;;
esac

# Build as the invoking user, not root, so node_modules and caches stay theirs.
as_user() { if [ "$BUILD_USER" = root ]; then bash -c "$1"; else sudo -u "$BUILD_USER" env PATH="$PATH" bash -c "$1"; fi; }

echo "==> Packages"
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -y -q nginx certbot python3-certbot-nginx curl

echo "==> Frontend"
if command -v npm >/dev/null; then
  as_user "cd '$REPO/web' && { test -d node_modules || npm ci; } && npm run build"
fi
[ -f "$REPO/web/dist/index.html" ] || { echo "web/dist missing — install Node, or run make build-prod locally and copy web/dist"; exit 1; }

echo "==> API"
BIN=$REPO/bin/server-linux-$ARCH
if command -v go >/dev/null; then
  as_user "cd '$REPO/api' && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o '$BIN' ./cmd/server"
fi
[ -f "$BIN" ] || { echo "$BIN missing — install Go, or run make build-prod ARCH=$ARCH locally and copy bin/"; exit 1; }

echo "==> Install to $APP_DIR"
id whatsapp >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin whatsapp
mkdir -p "$APP_DIR"/{bin,web,knowledge}
chmod 755 "$APP_DIR"
if [ -f "$APP_DIR/bin/server" ]; then cp -p "$APP_DIR/bin/server" "$APP_DIR/bin/server.prev"; fi
install -m 755 "$BIN" "$APP_DIR/bin/server"
rm -rf "$APP_DIR/web" "$APP_DIR/knowledge"
cp -r "$REPO/web/dist" "$APP_DIR/web"
cp -r "$REPO/api/knowledge" "$APP_DIR/knowledge"
chmod -R a+rX "$APP_DIR/web" "$APP_DIR/knowledge"
install -m 600 "$ENV_SRC" "$APP_DIR/.env"

echo "==> systemd unit"
sed -e "s#__APP_DIR__#$APP_DIR#g" "$REPO/deploy/whatsapp.service" > /etc/systemd/system/whatsapp.service
systemctl daemon-reload
systemctl enable whatsapp >/dev/null
systemctl restart whatsapp

echo "==> nginx site for $DOMAIN -> 127.0.0.1:$API_PORT"
sed -e "s#__APP_DIR__#$APP_DIR#g" -e "s#__DOMAIN__#$DOMAIN#g" -e "s#__API_PORT__#$API_PORT#g" \
  "$REPO/deploy/nginx.conf" > /etc/nginx/sites-available/whatsapp
ln -sf /etc/nginx/sites-available/whatsapp /etc/nginx/sites-enabled/whatsapp
rm -f /etc/nginx/sites-enabled/default
nginx -t
systemctl reload nginx
if command -v ufw >/dev/null && ufw status | grep -q active; then
  ufw allow 'Nginx Full' >/dev/null
fi

if [ -n "$CERT_EMAIL" ]; then
  echo "==> HTTPS certificate"
  certbot --nginx -d "$DOMAIN" --non-interactive --agree-tos -m "$CERT_EMAIL" --redirect
else
  echo "==> Skipping HTTPS (pass a cert email as the 2nd argument; Meta webhooks need HTTPS)"
fi

echo "==> Health check"
for _ in 1 2 3 4 5; do
  if curl -fsS "http://127.0.0.1:$API_PORT/healthz" >/dev/null; then
    echo "    API is up. Open: http${CERT_EMAIL:+s}://$DOMAIN"
    exit 0
  fi
  sleep 2
done
echo "    API did not answer — check: sudo journalctl -u whatsapp -n 50"
exit 1
``