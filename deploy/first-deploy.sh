#!/usr/bin/env bash
# One-time bootstrap of a fresh Ubuntu/Debian server: tools, GitHub deploy key, clone, database,
# .env, then the first deploy. Safe to re-run: it skips what is already done and tells you what
# to do when it needs you (add the deploy key, fill in .env).
#
# This file can be copied to the server on its own (it does not need the repo to exist yet):
#   scp deploy/first-deploy.sh root@SERVER:/root/ && ssh root@SERVER 'sudo bash /root/first-deploy.sh'
#
#   DOMAIN      site domain, DNS A record must already point here   (default: automation.eyevixa.com)
#   CERT_EMAIL  Let's Encrypt email                                 (default: lahirushirant@gmail.com)
#   REPO_URL    git remote                                          (default: git@github.com:lahirusb97/go-whatbot.git)
#   SRC_DIR     where to clone                                      (default: /var/local/whatsapp-support/go-whatbot)
#   DB_PASS     set it to install Postgres and create the DB+role (DB_NAME/DB_USER default: whatsapp)
set -euo pipefail

DOMAIN=${DOMAIN:-automation.eyevixa.com}
CERT_EMAIL=${CERT_EMAIL:-lahirushirant@gmail.com}
REPO_URL=${REPO_URL:-git@github.com:lahirusb97/go-whatbot.git}
SRC_DIR=${SRC_DIR:-/var/local/whatsapp-support/go-whatbot}
GO_NEEDED=1.26
NODE_MAJOR=22
KEY=$HOME/.ssh/go-whatbot-deploy

[ "$(id -u)" = 0 ] || { echo "run with sudo: sudo bash $0"; exit 1; }
export DEBIAN_FRONTEND=noninteractive
export PATH=$PATH:/usr/local/go/bin

echo "==> DNS check"
IP=$(curl -fsS https://api.ipify.org || true)
DNS=$(getent hosts "$DOMAIN" | awk '{print $1}' | head -n1 || true)
echo "    $DOMAIN -> ${DNS:-not found}   (this server: ${IP:-unknown})"
if [ -n "$IP" ] && [ "$DNS" != "$IP" ]; then
  echo "    WARNING: DNS does not point at this server yet; the HTTPS step will fail until it does."
fi

echo "==> Base packages"
apt-get update -q
apt-get install -y -q git curl ca-certificates openssl rsync
[ -z "${DB_PASS:-}" ] || apt-get install -y -q postgresql

echo "==> Go >= $GO_NEEDED"
have_go() { command -v go >/dev/null && [ "$(printf '%s\n%s\n' "$GO_NEEDED" "$(go env GOVERSION | sed 's/^go//')" | sort -V | head -n1)" = "$GO_NEEDED" ]; }
if ! have_go; then
  case $(uname -m) in x86_64) A=amd64 ;; aarch64 | arm64) A=arm64 ;; *) echo "unsupported CPU"; exit 1 ;; esac
  V=$(curl -fsS 'https://go.dev/VERSION?m=text' | head -n1)
  echo "    installing $V"
  curl -fsSL "https://go.dev/dl/$V.linux-$A.tar.gz" | tar -C /usr/local -xz --overwrite
fi
go version

echo "==> Node >= 20.19 (Vite needs it)"
if ! command -v node >/dev/null || [ "$(node -p 'process.versions.node.split(".")[0]')" -lt 20 ]; then
  curl -fsSL "https://deb.nodesource.com/setup_${NODE_MAJOR}.x" | bash -
  apt-get install -y -q nodejs
fi
node -v

echo "==> GitHub deploy key"
mkdir -p ~/.ssh && chmod 700 ~/.ssh
if [ ! -f "$KEY" ]; then
  ssh-keygen -t ed25519 -f "$KEY" -N "" -C "$(hostname) deploy" >/dev/null
fi
grep -q 'go-whatbot-deploy' ~/.ssh/config 2>/dev/null || cat >> ~/.ssh/config <<CFG
Host github.com
  IdentityFile $KEY
  IdentitiesOnly yes
  StrictHostKeyChecking accept-new
CFG
chmod 600 ~/.ssh/config
# ssh -T exits 1 even on success, so judge by its message instead.
gh_ok() { [[ $(ssh -T -o BatchMode=yes git@github.com 2>&1 || true) == *"successfully authenticated"* ]]; }
if [[ $REPO_URL == git@github.com:* ]] && ! gh_ok; then
  echo
  echo "    Add this public key on GitHub: repo -> Settings -> Deploy keys -> Add deploy key"
  echo "    (leave 'Allow write access' unchecked):"
  echo
  cat "$KEY.pub"
  echo
  read -rp "    Press Enter once it is added... " _
  gh_ok || { echo "GitHub still rejects the key — check it was added to the right repo, then re-run."; exit 1; }
fi

echo "==> Code in $SRC_DIR"
if [ -d "$SRC_DIR/.git" ]; then
  git -C "$SRC_DIR" remote set-url origin "$REPO_URL"
  git -C "$SRC_DIR" pull --ff-only
else
  mkdir -p "$(dirname "$SRC_DIR")"
  git clone "$REPO_URL" "$SRC_DIR"
fi
cd "$SRC_DIR"

echo "==> .env"
if [ ! -f .env ]; then
  cp .env.example .env
  chmod 600 .env
  sed -i "s#^JWT_SECRET=.*#JWT_SECRET=$(openssl rand -hex 32)#" .env
  NEW_ENV=1
fi

if [ -n "${DB_PASS:-}" ]; then
  echo "==> Postgres database"
  systemctl enable --now postgresql
  ENV_FILE=.env DB_PASS="$DB_PASS" bash deploy/create-db.sh
fi

if [ -n "${NEW_ENV:-}" ]; then
  echo
  echo "Created $SRC_DIR/.env from the example (JWT_SECRET generated, DATABASE_URL set if DB_PASS was given)."
  echo "Fill in the rest, then run this script again:"
  echo "    nano $SRC_DIR/.env     # WA_*, OPENAI_API_KEY, ADMIN_EMAIL, a STRONG ADMIN_PASSWORD, AI_MODE"
  exit 0
fi

echo "==> Checking .env"
val() { sed -n "s/^$1=//p" .env | tail -n1; }
bad=0
for k in DATABASE_URL JWT_SECRET WA_PHONE_NUMBER_ID WA_ACCESS_TOKEN WA_APP_SECRET WA_VERIFY_TOKEN OPENAI_API_KEY ADMIN_EMAIL ADMIN_PASSWORD; do
  [ -n "$(val $k)" ] || { echo "    missing: $k"; bad=1; }
done
[ "$(val JWT_SECRET)" != "change-me" ] || { echo "    JWT_SECRET is still change-me"; bad=1; }
case "$(val ADMIN_PASSWORD)" in admin@123 | admin | password | 123456) echo "    ADMIN_PASSWORD is too weak"; bad=1 ;; esac
[ "$bad" = 0 ] || { echo "Fix $SRC_DIR/.env and run this script again."; exit 1; }

echo "==> First deploy"
bash deploy/install.sh "$DOMAIN" "$CERT_EMAIL"

echo
echo "Live: https://$DOMAIN"
echo "Webhook URL for Meta: https://$DOMAIN/webhook   (verify token = WA_VERIFY_TOKEN)"
echo "From now on, to release an update: cd $SRC_DIR && sudo bash deploy/update.sh"
