# Makefile
.PHONY: test run run-admin build exe setup dev-cert container-verify container-scan database-backup database-backup-status monitoring-backup-status database-backup-prune database-restore-drill database-restore-drill-status database-recovery-test desktop-build desktop-dev-setup desktop-dev-tools desktop-dev-ca desktop-dev-ca-trust desktop-dev-ca-untrust desktop-release desktop-release-unsigned

VM_PROJECT_PATH ?= ~/projects/go_server_template
DESKTOP_REPO ?= ../../HabitReserve_Clients
RELEASE_REPOSITORY ?= tbkmax/HabitReserve_Clients
DATABASE_BACKUP_DIR ?= artifacts/database-backups
DATABASE_BACKUP_MAX_AGE_HOURS ?= 26
DATABASE_BACKUP_RECENT_HOURS ?= 48
DATABASE_BACKUP_DAILY_DAYS ?= 14
DATABASE_BACKUP_WEEKLY_WEEKS ?= 8
DATABASE_BACKUP_MONTHLY_MONTHS ?= 12
DATABASE_RESTORE_DRILL_MAX_AGE_HOURS ?= 2160
DATABASE_RECOVERY_ARGS ?=

run:
	go run ./cmd/server

run-admin:
	go run ./cmd/admin

test:
	go test -v ./...
	node --test web/static/js/account-nav.test.js
	node --test web/static/js/auth-form.test.js
	node --test web/static/js/direct-messages.test.js
	node --test web/static/js/friends.test.js
	node --test web/static/js/home.test.js
	node --test web/static/js/passkey.test.js
	node --test web/static/js/alpine-ui.test.js

build:
	go build -o bin/server ./cmd/server
	go build -o bin/admin ./cmd/admin

exe:
	./bin/server

setup:
	[ ! -f .env ] && cp .env.example .env
	python3 ./scripts/generate_env.py

dev-cert:
	go run ./scripts/generate_dev_tls.go

container-verify:
	bash ./scripts/verify_containers.sh

container-scan:
	bash ./scripts/scan_container_images.sh

database-backup:
	bash ./scripts/database_recovery.sh backup --backup-dir "$(DATABASE_BACKUP_DIR)" $(DATABASE_RECOVERY_ARGS)

database-backup-status:
	bash ./scripts/database_recovery.sh status --backup-dir "$(DATABASE_BACKUP_DIR)" --max-age-hours "$(DATABASE_BACKUP_MAX_AGE_HOURS)"

monitoring-backup-status:
	bash ./scripts/monitor_backup_status.sh

database-backup-prune:
	bash ./scripts/database_recovery.sh prune --backup-dir "$(DATABASE_BACKUP_DIR)" --recent-hours "$(DATABASE_BACKUP_RECENT_HOURS)" --daily-days "$(DATABASE_BACKUP_DAILY_DAYS)" --weekly-weeks "$(DATABASE_BACKUP_WEEKLY_WEEKS)" --monthly-months "$(DATABASE_BACKUP_MONTHLY_MONTHS)"

database-restore-drill:
	@test -n "$(BACKUP_SET)" || { echo "BACKUP_SET is required" >&2; exit 2; }
	bash ./scripts/database_recovery.sh restore-drill --backup-set "$(BACKUP_SET)" $(DATABASE_RECOVERY_ARGS)

database-restore-drill-status:
	bash ./scripts/database_recovery.sh drill-status --max-age-hours "$(DATABASE_RESTORE_DRILL_MAX_AGE_HOURS)"

database-recovery-test:
	bash ./scripts/test_database_recovery.sh

desktop-build:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(DESKTOP_REPO)/build.ps1"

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
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(DESKTOP_REPO)/build.ps1" -Release -ServerUrl "$(SERVER_URL)" -Version "$(VERSION)" -ReleaseRepository "$(RELEASE_REPOSITORY)" -SigningCertificateThumbprint "$(SIGNING_CERT_THUMBPRINT)"

desktop-release-unsigned:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(DESKTOP_REPO)/build.ps1" -Release -AllowUnsigned -ServerUrl "$(SERVER_URL)" -Version "$(VERSION)" -ReleaseRepository "$(RELEASE_REPOSITORY)"
