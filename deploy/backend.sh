#!/usr/bin/env bash
# Backend-only update on the server: git pull, build the Go API, install it, copy .env, restart.
# Does not touch the frontend, nginx or HTTPS.
#
#   bash deploy/backend.sh            (run as your normal user; it uses sudo where needed)
#   NOPULL=1 bash deploy/backend.sh   (skip git pull, e.g. when you copied the code up yourself)
#   APP_DIR  install location (default: /opt/whatsapp)
set -euo pipefail

REPO=$(cd "$(dirname "$0")/.." && pwd)
APP_DIR=${APP_DIR:-/opt/whatsapp}
export PATH=$PATH:/usr/local/go/bin

if [ -z "${NOPULL:-}" ]; then
  echo "==> git pull"
  git -C "$REPO" pull --ff-only
fi

echo "==> Build"
TMP=$(mktemp)
trap 'rm -f "$TMP"' EXIT
(cd "$REPO/api" && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$TMP" ./cmd/server)

echo "==> Install"
[ -f "$APP_DIR/bin/server" ] && sudo cp -p "$APP_DIR/bin/server" "$APP_DIR/bin/server.prev"
sudo install -m 755 "$TMP" "$APP_DIR/bin/server"
ENV_SRC=$REPO/.env.production
[ -f "$ENV_SRC" ] || ENV_SRC=$REPO/.env
sudo install -m 600 "$ENV_SRC" "$APP_DIR/.env"
sudo rm -rf "$APP_DIR/knowledge"
sudo cp -r "$REPO/api/knowledge" "$APP_DIR/knowledge"
sudo chmod -R a+rX "$APP_DIR/knowledge"

echo "==> systemd unit"   # picks up changes such as StateDirectory (where saved media lives)
sed -e "s#__APP_DIR__#$APP_DIR#g" "$REPO/deploy/whatsapp.service" | sudo tee /etc/systemd/system/whatsapp.service >/dev/null
sudo systemctl daemon-reload

echo "==> Restart"
sudo systemctl restart whatsapp
PORT=$(sed -n 's/^PORT=//p' "$ENV_SRC" | tail -n1)
for _ in 1 2 3 4 5; do
  sleep 2
  if curl -fsS "http://127.0.0.1:${PORT:-8090}/healthz" >/dev/null; then
    echo "deployed OK"
    exit 0
  fi
done
echo "API did not answer. Logs: sudo journalctl -u whatsapp -n 50"
echo "Roll back:  sudo mv $APP_DIR/bin/server.prev $APP_DIR/bin/server && sudo systemctl restart whatsapp"
exit 1
