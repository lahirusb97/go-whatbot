# Deploying a Go API + static web app to a single VPS

## QUICK ANSWER: release the WhatsApp bot (read this first)

This project's server: repo at `/var/www/go-whatbot`, installed to `/opt/whatsapp`, service `whatsapp`, port 8090.

**1. On your laptop: commit and push** (the server can only pull what is on GitHub).
```bash
git add -A && git commit -m "your message" && git push
```

**2. On the server: pull, build and restart** (run as `ubuntu`, NOT with sudo, NOT as `./release.sh`):
```bash
cd /var/www/go-whatbot
bash deploy/release.sh
```
It does: `git pull` -> `npm ci` + web build -> copy web to `/opt/whatsapp/web` -> `deploy/backend.sh`
(Go build, keep old binary as `server.prev`, copy `knowledge/`, copy the repo's `.env` to `/opt/whatsapp/.env`,
restart, health check). It ends with `deployed OK`.

**Backend only** (no web change, faster): `bash deploy/backend.sh`

**3. Check it worked:**
```bash
systemctl status whatsapp --no-pager
sudo journalctl -u whatsapp -n 50 --no-pager
curl http://127.0.0.1:8090/healthz
```

**Roll back if it is broken:**
```bash
cd /opt/whatsapp/bin && sudo mv server server.bad && sudo mv server.prev server && sudo systemctl restart whatsapp
```

### Errors we have hit
| Error | Cause | Fix |
|---|---|---|
| `sudo: cannot execute ... Permission denied` | script file is not executable, and it must not run under sudo anyway | `bash deploy/release.sh` (no sudo, no `./`). After the chmod commit is pulled, `./deploy/release.sh` also works |
| `run without sudo: bash deploy/release.sh` | you used sudo | drop the `sudo` |
| `npm not found` | Node comes from nvm and is not loaded | `. ~/.nvm/nvm.sh` then run again |
| `.env` not found / old settings in effect | `backend.sh` copies `/var/www/go-whatbot/.env` (or `.env.production`) over `/opt/whatsapp/.env` | edit the `.env` in the repo folder on the server, then release again |
| `git pull` refuses (not fast-forward / local changes) | someone edited files on the server | `git -C /var/www/go-whatbot status`, discard or commit them, run again |
| `API did not answer` | app crashed on start | `sudo journalctl -u whatsapp -n 50`, fix, or roll back (above) |
| Changed code is not live | change was not pushed | commit + `git push` first, check with `git log -1` on the server |

Settings change only (no code): edit `.env` in `/var/www/go-whatbot`, then `bash deploy/backend.sh`.
Database migrations (`api/migrations/*.sql`) run automatically when the API starts.

---

A reusable recipe, taken from this project's `deploy/` folder. It puts a Go backend and a built
frontend (React/Vite or any static site) behind **nginx + HTTPS**, runs the backend under
**systemd**, and updates with one command.

```
Internet ──► nginx :80/:443 ──┬─► /            static files  (/opt/<app>/web)
 (domain + Let's Encrypt)     └─► /api, /webhook, /healthz ──► Go binary 127.0.0.1:<PORT> (systemd) ──► Postgres
```

## 0. Requirements
- Ubuntu/Debian VPS with a public IP and root/sudo access.
- A domain/subdomain with an **A record → the server IP** (check: `getent hosts app.example.com`).
- The repo reachable from the server (GitHub etc.), or a way to copy files.
- Production secrets in `.env` on the server (never commit it; `.env` is in `.gitignore`).

## 1. File layout to copy into each new app

```
deploy/
  install.sh        build + install + nginx + systemd + HTTPS (run on the server; safe to re-run)
  update.sh         git pull, then install.sh  (the everyday command)
  nginx.conf        nginx site template (placeholders __DOMAIN__ __APP_DIR__ __API_PORT__)
  <app>.service     systemd unit template (placeholder __APP_DIR__)
  create-db.sh      optional: create Postgres role + database
.env.example        every setting the app needs, with dummy values
```

Rename per app: service name, `/opt/<app>` directory, system user, nginx site file, the `upstream`
name, and the defaults at the top of `update.sh` (`DOMAIN`, `CERT_EMAIL`).

## 2. The pieces

### `deploy/<app>.service` (systemd)
```ini
[Unit]
Description=<App> API
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
Type=simple
User=<app>
Group=<app>
WorkingDirectory=__APP_DIR__
# Read by systemd as root, so .env can stay chmod 600.
EnvironmentFile=__APP_DIR__/.env
ExecStart=__APP_DIR__/bin/server
Restart=always
RestartSec=3
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```
`ProtectSystem=strict` makes the whole filesystem read-only for the service. If your app writes
files (uploads, a SQLite file), add `ReadWritePaths=__APP_DIR__/data`.

### `deploy/nginx.conf` (site template)
```nginx
upstream app_api {
    server 127.0.0.1:__API_PORT__;
    keepalive 16;
}

server {
    listen 80;
    listen [::]:80;
    server_name __DOMAIN__;

    root __APP_DIR__/web;
    index index.html;
    client_max_body_size 20m;

    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;

    # Server-sent events: no buffering, long-lived connection (drop if unused).
    location = /api/v1/events { proxy_pass http://app_api; proxy_buffering off; proxy_cache off; proxy_read_timeout 1h; }

    location /api/    { proxy_pass http://app_api; }
    location /webhook { proxy_pass http://app_api; }   # drop if you have no webhooks
    location = /healthz { proxy_pass http://app_api; }

    # Hashed build assets never change.
    location /assets/ { expires 1y; add_header Cache-Control "public, immutable"; try_files $uri =404; }

    # SPA fallback.
    location / { add_header Cache-Control "no-cache"; try_files $uri $uri/ /index.html; }
}
```
Listens on port 80 only. `certbot --nginx` adds the 443 block and the HTTP→HTTPS redirect.
That is why `install.sh` needs the cert email on **every** run: it rewrites this file from the
template, and certbot re-adds HTTPS.

### `deploy/install.sh` (what it does, in order)
1. Needs `sudo`, a domain, and an `.env.production` (or `.env`) in the repo root.
2. `apt-get install nginx certbot python3-certbot-nginx curl`.
3. Frontend: if `npm` exists, `npm ci` (first time) + `npm run build`; otherwise requires a prebuilt `web/dist`.
4. API: if `go` exists, `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o bin/server-linux-<arch> ./cmd/server`; otherwise requires a prebuilt binary.
5. Installs to `/opt/<app>`: creates the system user, keeps the old binary as `bin/server.prev`
   (for rollback), copies `bin/server`, `web/`, any runtime data folders (here `knowledge/`), and
   `.env` (mode 600).
6. Writes the systemd unit and restarts the service.
7. Writes the nginx site, enables it, removes the default site, `nginx -t`, reload, opens the firewall if `ufw` is active.
8. Runs certbot when a cert email is given.
9. Health check: `curl http://127.0.0.1:<PORT>/healthz` (5 tries).

Your app needs a cheap `GET /healthz` that returns 200. Everything above assumes it exists.

### `deploy/update.sh`
```bash
#!/usr/bin/env bash
set -euo pipefail
DOMAIN=${DOMAIN:-app.example.com}
CERT_EMAIL=${CERT_EMAIL:-you@example.com}
REPO=$(cd "$(dirname "$0")/.." && pwd)
[ "$(id -u)" = 0 ] || { echo "run with sudo: sudo bash deploy/update.sh"; exit 1; }

if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then
  sudo -u "$SUDO_USER" git -C "$REPO" pull --ff-only
else
  git -C "$REPO" pull --ff-only
fi
git -C "$REPO" log -1 --format='    now at %h %s'

bash "$REPO/deploy/install.sh" "$DOMAIN" "$CERT_EMAIL"
```

## 3. First-time setup on a new server

```bash
# 1. Tools (only needed because we build on the server)
apt-get update && apt-get install -y git golang-go nodejs npm postgresql
#    golang-go from apt can be too old for go.mod: install a current Go from go.dev if the build complains.

# 2. Code
git clone <repo-url> /var/local/<app> && cd /var/local/<app>

# 3. Database (optional; prints/updates DATABASE_URL)
ENV_FILE=.env DB_NAME=app DB_USER=app DB_PASS='<strong password>' bash deploy/create-db.sh

# 4. Configure
cp .env.example .env && nano .env       # real secrets, strong JWT_SECRET, strong admin password

# 5. Go live
sudo bash deploy/install.sh app.example.com you@example.com
curl -s https://app.example.com/healthz
```

## 4. Every update after that

On your laptop: commit and push. On the server:
```bash
cd /var/local/<app> && sudo bash deploy/update.sh      # full: also redoes nginx + HTTPS
# or, for this WhatsApp bot (no sudo, see QUICK ANSWER at the top):
cd /var/www/go-whatbot && bash deploy/release.sh
```

## 5. Operations cheat sheet

| Task | Command |
|---|---|
| Logs (live) | `sudo journalctl -u <app> -f -n 100` |
| Status | `systemctl status <app> --no-pager` |
| Change a setting | edit `.env` in the repo folder, then `sudo bash deploy/update.sh` (or `sudo install -m 600 .env /opt/<app>/.env && sudo systemctl restart <app>`) |
| Roll back the binary | `cd /opt/<app>/bin && sudo mv server server.bad && sudo mv server.prev server && sudo systemctl restart <app>` |
| Renew HTTPS | automatic (certbot timer); test with `sudo certbot renew --dry-run` |
| Nginx config check | `sudo nginx -t` |

## 6. Optional: deploy from your laptop instead
The `Makefile` in this repo does the same without building on the server: `make build-prod`
(cross-compiles `GOOS=linux`, builds the web app), `rsync`s `web/dist` and the binary over SSH, swaps
the binary (keeping `server.prev`), restarts, and health-checks. Targets: `setup` (one time),
`env`, `deploy`, `rollback`, `logs`, `status`. It needs `deploy/deploy.env` (`HOST=user@ip`,
`DOMAIN`, `CERT_EMAIL`) and your SSH key installed on the server (`ssh-copy-id`). Use it when
you don't want Go/Node on the server; otherwise the server-side scripts above are simpler.

## 7. Gotchas we hit
- **A file must be committed before the server can pull it.** An untracked `install.sh` never reached the server.
- **`ls` hides dotfiles**: use `ls -a` to see `.env`.
- **`make deploy` says "HOST is not set"** when run on the server: it's a laptop-side command.
- **Run `install.sh` with the cert email every time**, or nginx loses its HTTPS block.
- **Admin accounts**: if the app creates its admin from `.env` at startup, change the password in
  `.env` and re-run the update. Changing the *email* creates a second admin; the old one stays.
- **Webhooks (WhatsApp/Meta etc.) require HTTPS** and the exact verify token / app secret from `.env`.
- **Secrets**: rotate any key that was ever pasted into a chat or committed. Keep `.env` out of git and `chmod 600`.
- **Tests that touch a database** should use a throwaway schema (as `testdb_test.go` does), never the live DB.

## 8. Checklist for a new app
- [ ] DNS A record → server IP
- [ ] `/healthz` endpoint exists
- [ ] Port chosen in `.env` (`PORT=`) and unique per app on the server
- [ ] Renamed: service, user, `/opt/<app>`, nginx site + upstream, `update.sh` defaults
- [ ] Runtime data folders added to the `install.sh` copy step (like `knowledge/`)
- [ ] `.env` filled in on the server, not committed
- [ ] `install.sh` run once, `update.sh` for every release
