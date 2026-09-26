# Makefile
.PHONY: test run run-admin build exe setup dev-cert

run:
	go run ./cmd/server

run-admin:
	go run ./cmd/admin

test:
	go test -v ./...
	node --test web/static/js/account-nav.test.js
	node --test web/static/js/direct-messages.test.js

build:
	go build -o bin/server ./cmd/server
	go build -o bin/admin ./cmd/admin

exe:
	./bin/server

setup:
	[ ! -f .env ] && cp .env.example .env

dev-cert:
	go run ./scripts/generate_dev_tls.go
