# Makefile
.PHONY: test run build exe setup

run:
	go run ./cmd/server

test:
	go test -v ./... 

build:
	go build -o bin/server ./cmd/server

exe:
	./bin/server

setup:
	[ ! -f .env ] && cp .env.example .env