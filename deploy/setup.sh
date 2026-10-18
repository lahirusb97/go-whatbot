#!/usr/bin/env bash
# One-time server setup (Ubuntu/Debian). Run by `make setup`; safe to re-run.
# Expects: APP_DIR DOMAIN API_PORT DEPLOY_USER, optional DB_NAME DB_USER DB_PASS CERT_EMAIL.
set -euo pipefail
cd "$(dirname "$0")"

echo "==> Packages"
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -y -q nginx rsync certbot python3-certbot-nginx
if [ -n "${DB_PASS:-}" ]; then
  apt-get install -y -q postgresql
fi

echo "==> App user and directories"
id whatsapp >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin whatsapp
mkdir -p "$APP_DIR"/{bin,web,knowledge}
chown -R "$DEPLOY_USER:$DEPLOY_USER" "$APP_DIR"
chmod 755 "$APP_DIR"
if [ ! -f "$APP_DIR/.env" ]; then
  install -m 600 -o "$DEPLOY_USER" -g "$DEPLOY_USER" /dev/null "$APP_DIR/.env"
  echo "    created empty $APP_DIR/.env — upload it with: make env"
fi

if [ -n "${DB_PASS:-}" ]; then
  echo "==> Postgres database $DB_NAME"
  systemctl enable --now postgresql
  sudo -u postgres psql -v ON_ERROR_STOP=1 -q <<SQL
DO \$\$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '$DB_USER') THEN
    CREATE ROLE "$DB_USER" LOGIN PASSWORD '$DB_PASS';
  ELSE
    ALTER ROLE "$DB_USER" PASSWORD '$DB_PASS';
  END IF;
END \$\$;
SQL
  sudo -u postgres psql -tAc "SELECT 1 FROM pg_database WHERE datname = '$DB_NAME'" | grep -q 1 \
    || sudo -u postgres createdb -O "$DB_USER" "$DB_NAME"
  echo "    DATABASE_URL=postgres://$DB_USER:<DB_PASS>@localhost:5432/$DB_NAME?sslmode=disable"
fi

echo "==> systemd unit"
sed -e "s#__APP_DIR__#$APP_DIR#g" whatsapp.service > /etc/systemd/system/whatsapp.service
systemctl daemon-reload
systemctl enable whatsapp >/dev/null

echo "==> nginx site for $DOMAIN"
sed -e "s#__APP_DIR__#$APP_DIR#g" -e "s#__DOMAIN__#$DOMAIN#g" -e "s#__API_PORT__#$API_PORT#g" \
  nginx.conf > /etc/nginx/sites-available/whatsapp
ln -sf /etc/nginx/sites-available/whatsapp /etc/nginx/sites-enabled/whatsapp
rm -f /etc/nginx/sites-enabled/default
nginx -t
systemctl reload nginx

if [ -n "${CERT_EMAIL:-}" ]; then
  echo "==> HTTPS certificate"
  certbot --nginx -d "$DOMAIN" --non-interactive --agree-tos -m "$CERT_EMAIL" --redirect
else
  echo "==> Skipping HTTPS (set CERT_EMAIL to get a Let's Encrypt certificate)"
fi

if command -v ufw >/dev/null && ufw status | grep -q active; then
  ufw allow 'Nginx Full' >/dev/null
fi

echo "==> Setup done"
