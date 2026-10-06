export PATH := $(PATH):/usr/local/go/bin

.PHONY: dev-api dev-web build test

dev-api:
	cd api && go run ./cmd/server

dev-web:
	cd web && npm run dev

build:
	cd web && npm run build
	cd api && go build -o ../bin/server ./cmd/server

test:
	cd api && go test ./...
