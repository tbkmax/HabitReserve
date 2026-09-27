# Backup procedure

1. Confirm the database is running: `docker compose ps db`. Continue only when `db` shows `healthy`.

2. Create a backup: `make database-backup DATABASE_BACKUP_DIR=/safe/time-bank-backups`.

3. Wait for `Backup complete: /safe/time-bank-backups/timebank-...`. If the command prints an error or does not print `Backup complete`, the backup failed.

4. Verify the newest backup: `make database-backup-status DATABASE_BACKUP_DIR=/safe/time-bank-backups`.

5. Confirm the status command prints `checksum: valid` and exits without an error. The backup is not verified if the checksum is invalid, the backup is stale, or the command fails.

6. Copy the complete `timebank-...` directory to encrypted off-host storage. A copy kept only on the database server is not a complete production backup.

7. Configure the production scheduler to run steps 2–6 automatically. Until TODO 21 configures that scheduler and off-host storage, backups must be started manually.

8. During an emergency, stop normal application writes first. If the database is still readable and creating a backup will not worsen the incident, run steps 2–6 to create a last-chance backup.

9. Test a backup without touching production: `make database-restore-drill BACKUP_SET=/safe/time-bank-backups/timebank-YYYYMMDDTHHMMSSZ`.

10. Confirm the drill prints `Restore drill passed`. Then run `make database-restore-drill-status` and confirm it prints `result: passed`.

11. Do not overwrite the production database with the drill command. For an actual production restore, follow the manual recovery checklist in `doc/database_backup_and_recovery.md` and obtain operator approval for the selected recovery point.
