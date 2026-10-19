export PATH := $(PATH):/usr/local/go/bin

# Deploy settings live in deploy/deploy.env (copy deploy/deploy.env.example).
# Any of them can also be overridden on the command line: make deploy HOST=...
-include deploy/deploy.env

HOST       ?=
DOMAIN     ?=
APP_DIR    ?= /opt/whatsapp
API_PORT   ?= 8090
ARCH       ?= amd64
ENV_FILE   ?= .env.production
CERT_EMAIL ?=
DB_NAME    ?= whatsapp
DB_USER    ?= whatsapp
DB_PASS    ?=
SSH_OPTS   ?=
# Superuser connection for `make db` (default: sudo -u postgres psql)
ADMIN_URL  ?=

SSH   := ssh $(SSH_OPTS)
RSYNC := rsync -az --info=stats0 -e "ssh $(SSH_OPTS)"
BIN   := bin/server-linux-$(ARCH)

.PHONY: admin db dev-api dev-web build test \
        build-prod setup env deploy deploy-web deploy-api rollback logs status ssh check-host

admin:
	cd api && go run ./cmd/mkadmin $(EMAIL) $(PASSWORD)

# Local DB: create role + database, own the public schema, write DATABASE_URL into .env.
# make db [DB_PASS=...] [ADMIN_URL=postgres://postgres:pw@localhost:5432/postgres]
db:
	@DB_NAME='$(DB_NAME)' DB_USER='$(DB_USER)' DB_PASS='$(DB_PASS)' ADMIN_URL='$(ADMIN_URL)' \
		ENV_FILE=.env bash deploy/create-db.sh

dev-api:
	cd api && go run ./cmd/server

dev-web:
	cd web && npm run dev

build:
	cd web && npm run build
	cd api && go build -o ../bin/server ./cmd/server

test:
	cd api && go test ./...

# ---------------------------------------------------------------- deploy

check-host:
	@test -n "$(HOST)" || { echo "HOST is not set (e.g. HOST=ubuntu@1.2.3.4) — see deploy/deploy.env.example"; exit 1; }

# Linux binary + static frontend, built locally so the server needs neither Go nor Node.
build-prod:
	cd web && { test -d node_modules || npm ci; } && npm run build
	cd api && CGO_ENABLED=0 GOOS=linux GOARCH=$(ARCH) go build -trimpath -ldflags="-s -w" -o ../$(BIN) ./cmd/server

# One time per server: packages, app user, Postgres DB, systemd unit, nginx site, HTTPS.
setup: check-host
	@test -n "$(DOMAIN)" || { echo "DOMAIN is not set"; exit 1; }
	$(RSYNC) deploy/setup.sh deploy/create-db.sh deploy/nginx.conf deploy/whatsapp.service $(HOST):/tmp/whatsapp-setup/
	$(SSH) -t $(HOST) 'sudo APP_DIR=$(APP_DIR) DOMAIN=$(DOMAIN) API_PORT=$(API_PORT) DEPLOY_USER=$$(whoami) \
		CERT_EMAIL=$(CERT_EMAIL) DB_NAME=$(DB_NAME) DB_USER=$(DB_USER) DB_PASS='"'"'$(DB_PASS)'"'"' \
		bash /tmp/whatsapp-setup/setup.sh && rm -rf /tmp/whatsapp-setup'

# Upload production secrets ($(ENV_FILE) -> $(APP_DIR)/.env) and restart.
env: check-host
	@test -f "$(ENV_FILE)" || { echo "$(ENV_FILE) not found — copy .env.example and fill in production values"; exit 1; }
	$(RSYNC) --chmod=F600 $(ENV_FILE) $(HOST):$(APP_DIR)/.env
	$(SSH) -t $(HOST) 'sudo systemctl restart whatsapp'

# Everything: build, upload, swap binary (keeping the old one for rollback), restart, health check.
deploy: check-host build-prod deploy-web deploy-api

deploy-web: check-host
	$(RSYNC) --delete web/dist/ $(HOST):$(APP_DIR)/web/

deploy-api: check-host
	@test -f $(BIN) || $(MAKE) build-prod
	$(RSYNC) $(BIN) $(HOST):$(APP_DIR)/bin/server.new
	$(RSYNC) --delete api/knowledge/ $(HOST):$(APP_DIR)/knowledge/
	$(SSH) -t $(HOST) 'set -e; cd $(APP_DIR)/bin; chmod 755 server.new; \
		if [ -f server ]; then cp -p server server.prev; fi; mv server.new server; \
		sudo systemctl restart whatsapp; sleep 2; \
		curl -fsS http://127.0.0.1:$(API_PORT)/healthz && echo && echo "deployed OK" \
		|| { echo "health check failed — run: make logs   (or: make rollback)"; exit 1; }'

rollback: check-host
	$(SSH) -t $(HOST) 'set -e; cd $(APP_DIR)/bin; test -f server.prev; \
		mv server server.bad; mv server.prev server; mv server.bad server.prev; \
		sudo systemctl restart whatsapp && echo "rolled back"'

logs: check-host
	$(SSH) -t $(HOST) 'sudo journalctl -u whatsapp -f -n 100'

status: check-host
	$(SSH) -t $(HOST) 'systemctl status whatsapp --no-pager; curl -sS http://127.0.0.1:$(API_PORT)/healthz; echo'

ssh: check-host
	$(SSH) -t $(HOST) 'cd $(APP_DIR); exec $$SHELL -l'
