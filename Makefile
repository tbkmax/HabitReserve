# Makefile
.PHONY: test run build exe

run:
	clear
	go run ./cmd/server

test:
	clear
	go test -v ./... 

build:
	clear
	go build -o bin/server ./cmd/server

exe:
	clear
	./bin/server