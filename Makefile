# Makefile
.PHONY: test run run-admin build exe setup dev-cert container-verify container-scan desktop-build desktop-dev-setup desktop-dev-tools desktop-dev-ca desktop-dev-ca-trust desktop-dev-ca-untrust desktop-release desktop-release-unsigned

VM_PROJECT_PATH ?= ~/projects/go_server_template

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

container-verify:
	bash ./scripts/verify_containers.sh

container-scan:
	bash ./scripts/scan_container_images.sh

desktop-build:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File desktop/build.ps1

desktop-dev-setup: desktop-dev-ca-trust desktop-build

desktop-dev-tools:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/setup_desktop_dev_ca.ps1 -CheckOnly

desktop-dev-ca:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/setup_desktop_dev_ca.ps1 -RemoteHost "$(VM_SSH)" -RemoteProjectPath "$(VM_PROJECT_PATH)"

desktop-dev-ca-trust:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/setup_desktop_dev_ca.ps1 -RemoteHost "$(VM_SSH)" -RemoteProjectPath "$(VM_PROJECT_PATH)" -Trust

desktop-dev-ca-untrust:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/setup_desktop_dev_ca.ps1 -Untrust

desktop-release:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File desktop/build.ps1 -Release -ServerUrl "$(SERVER_URL)" -Version "$(VERSION)" -SigningCertificateThumbprint "$(SIGNING_CERT_THUMBPRINT)"

desktop-release-unsigned:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File desktop/build.ps1 -Release -AllowUnsigned -ServerUrl "$(SERVER_URL)" -Version "$(VERSION)"
