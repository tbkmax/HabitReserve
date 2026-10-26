# Database backup and recovery

This runbook explains how to protect and recover HabitReserve data. The normal
backup job can be automated. Replacing production data is intentionally a
manual, reviewed operation because choosing an older recovery point can remove
valid activity created after that point.

## What is protected

PostgreSQL is currently the durable application-data store. One database holds
public users and settings, HabitReserve state and sessions, rankings, friendships,
messages, presence/session records, administrators and audit events,
announcements, and account-cleanup policy. In-memory SSE subscriptions and
typing indicators are temporary and are recreated after a restart.

A complete recovery also needs:

- the exact approved public and admin image versions;
- deployment configuration and separately protected secret references;
- the public hostname, TLS termination, and network configuration; and
- any future avatar/banner object storage and its own versioned backup policy.

Database archives must never contain a copy of `.env`, `JWT_SECRET`, storage
keys, TLS private keys, or administrator passwords. Those values belong in the
deployment secret system and its break-glass recovery procedure.

The current recovery unit is the complete database. Restoring it is not a safe
way to undelete one account: doing that would also replace every other user's
changes after the selected backup. Self-service deletion remains immediate and
irreversible at the application level. Related live database rows are removed
by foreign-key cascades; historical copies age out with backup retention.

## Recovery objectives and owners

Before production launch, the operator must fill in and approve this table.
The real values and provider proof belong in TODO 21.

| Decision | Production value |
| --- | --- |
| Service owner and backup-failure contact | Not selected yet |
| Recovery point objective (maximum data loss) | Not selected yet |
| Recovery time objective (maximum outage) | Not selected yet |
| Backup schedule | Not selected yet |
| Retention and legal/privacy requirements | Not selected yet |
| Restore-drill frequency and next due date | Not selected yet |
| People allowed to authorize a production restore | Not selected yet |
| Off-host store, encryption-key owner, and break-glass path | Not selected yet |

The repository defaults are development examples, not approved production
objectives: a status warning after 26 hours, all sets for 48 hours, then the
newest set per UTC day for 14 days, per ISO week for 8 weeks, and per UTC month
for 12 months.

## Create a backup

Requirements:

- Linux, Docker, Docker Compose, `sha256sum`, and Git;
- a healthy Compose `db` service; and
- a host directory outside the `pgdata` volume.

The standard local command is:

```text
make database-backup DATABASE_BACKUP_DIR=/safe/staging/time-bank
```

For a non-default Compose project or environment file:

```text
make database-backup \
  DATABASE_BACKUP_DIR=/safe/staging/time-bank \
  DATABASE_RECOVERY_ARGS="--env-file /protected/time-bank.env --project-name timebank-prod"
```

The command streams a transactionally consistent, PostgreSQL custom-format
dump from the private database container to the host. It does not publish a
database port. A completed set contains:

- `database.dump`: data and schema;
- `database_roles.tsv`: role/capability inventory without role passwords;
- `migrations.tsv`: the applied forward-migration list;
- `restore.list`: proof that PostgreSQL can inspect the archive;
- `manifest.txt`: time, version, database, revision, image, and size metadata;
- `SHA256SUMS`: checksums for every file above.

Files are created with restrictive permissions in a hidden partial directory.
A failed backup removes that partial output and never reports it as complete.
The completed directory is named with a UTC time, such as
`timebank-20260927T010203Z`.

### Off-host copy is required

The local set is only a staging copy. A production scheduler must upload the
complete directory to encrypted storage outside the database host. Use a
dedicated write identity; restrict restore/read access separately. Enable
versioning, immutability, or deletion protection when the provider supports it
so a compromised host cannot erase the database and every backup together.

The production job is successful only after upload and remote checksum
verification. Monitor the last success time, age, size, checksum/list result,
upload result, and repeated failures. Send failure/staleness alerts through a
channel independent of the application containers.

The local default uses the Compose database owner. Production should set
`DATABASE_BACKUP_USER` in the scheduler's protected environment to a role that
can connect and read all application tables but cannot write them. This
Compose tool runs the PostgreSQL client inside the database container and does
not accept a password on its command line. If a production authentication
policy requires a credential, inject it through the provider's protected
secret/file mechanism rather than `.env`, arguments, the repository, or normal
logs. Database roles themselves are deployment infrastructure: recreate
reviewed roles/grants separately before switching an application to a
replacement database.

## Check backup status

```text
make database-backup-status DATABASE_BACKUP_DIR=/safe/staging/time-bank
```

This checks the newest set's structure and SHA-256 checksums, then fails if it
is older than the configured maximum age. It is suitable for a scheduler or
host-monitoring probe. A successful local status does not prove that the
off-host copy exists or that it can be decrypted.

The default Compose monitoring stack reads host textfile metrics. Schedule
`DATABASE_BACKUP_DIR=/safe/staging/time-bank make monitoring-backup-status`
after the local backup job. After the off-host uploader verifies remote
checksums, it must call `scripts/record_verified_offhost_backup.sh` with the
validated local backup set. Alert rules distinguish the local status from the
last remotely verified backup timestamp. See [monitoring](monitoring.md).

## Retention

First review a dry run:

```text
make database-backup-prune DATABASE_BACKUP_DIR=/safe/staging/time-bank
```

Apply only after every printed target has been reviewed:

```text
bash scripts/database_recovery.sh prune \
  --backup-dir /safe/staging/time-bank \
  --recent-hours 48 --daily-days 14 --weekly-weeks 8 --monthly-months 12 \
  --apply
```

Pruning recognizes only timestamped HabitReserve backup directories directly
below the configured root. It always preserves the newest checksum-valid set
and refuses to run when none is valid. Configure provider-side retention as a
second control; do not rely only on host pruning.

## Safe isolated restore drill

Choose a completed backup set and run:

```text
make database-restore-drill \
  BACKUP_SET=/safe/staging/time-bank/timebank-20260927T010203Z \
  DATABASE_RECOVERY_ARGS="--env-file /protected/time-bank.env --project-name timebank-prod"
```

The drill:

1. verifies the set and every checksum;
2. starts the `db-restore-drill` service on an internal-only network;
3. restores into a fresh PostgreSQL database held in tmpfs;
4. compares the restored `schema_migrations` with the backup manifest;
5. checks required tables, validated constraints, per-user rows, HabitReserve
   state, and leaderboard/session totals;
6. settles any running timers at the manifest cutoff inside the isolated copy;
7. starts isolated public and, when an administrator exists, admin services;
8. checks service health, public/admin authentication, timer/message/update
   reads, cleanup preview, and a safe registration write while both
   destructive-operation flags remain false;
9. records non-secret evidence under `artifacts/database-recovery/`; and
10. removes all isolated recovery containers and their tmpfs data.

For the admin authentication check, the drill resets one enabled administrator
to a temporary drill-only password inside the isolated copy. This revokes only
sessions in that temporary database; it never changes the source database, and
the restored copy is removed when the drill exits.

Increase `RESTORE_DRILL_TMPFS_SIZE` for a large archive. The drill never uses
the normal `db` service as its restore target. Keep evidence containing the
date, backup identifier, application/PostgreSQL versions, results, duration,
reviewer, accepted RPO/RTO, and next due date. Never commit an archive, real
user data, credentials, or encryption keys.

Run the full integration test on a clean Linux Docker host with:

```text
make database-recovery-test
```

It creates an isolated Compose project with representative public/admin data,
backs it up, deletes source data, restores the backup, runs application smoke
checks, proves corrupted data fails closed, and removes the test project. It
probes an available Docker subnet for its public network so it can run beside
an existing deployment.

Operators can inspect the newest local drill result and its age with:

```text
make database-restore-drill-status
```

The default staleness limit is 90 days and can be overridden with
`DATABASE_RESTORE_DRILL_MAX_AGE_HOURS`. This local status still needs a named
reviewer, accepted RPO/RTO, and next due date before it is production evidence.

## Running timers at a recovery boundary

A restored running timer still contains its old anchor. If production simply
starts days later, the next timer action could count the entire outage as work
or play. The drill reports how many timers were running.

Before reopening a real restored database, an authorized operator must choose
and record a cutoff. Normally this is the backup snapshot-window start from
`manifest.txt`, unless better point-in-time evidence exists. After reviewing
the affected rows, run the supplied settlement SQL only against the isolated
restored target:

```text
psql ... \
  -v recovery_cutoff='2026-09-27T01:02:03Z' \
  -f scripts/settle_restored_time_banks.sql
```

The transaction records only positive elapsed time through the approved
cutoff in milliseconds, updates balances and activity time, changes those
timers to idle, and refreshes leaderboard totals. The seconds columns are
derived from the millisecond values. Validate the result before switching
production traffic.

## Production recovery: manual checklist

Do not overwrite the live volume as a first step.

1. Declare an incident, record UTC time, severity, owner, and decision maker.
2. Stop public/admin writes and keep
   `ACCOUNT_CLEANUP_EXECUTION_ENABLED=false` and
   `ADMIN_ENABLE_PERMANENT_DELETE=false`. Close public traffic at the proxy.
3. Preserve application/database logs, audit records, deployment version, and
   infrastructure evidence. Take a last-chance backup only when the database is
   readable and doing so will not worsen corruption.
4. Identify the incident type and choose a recovery point. State the expected
   loss of valid writes between that point and now; obtain recorded approval.
5. Verify archive checksum, encryption-key access, PostgreSQL compatibility,
   free space, migration list, and exact application images.
6. Restore into a new isolated database or replacement volume. Do not start
   public/admin services against it yet.
7. Run database validation, settle restored running timers at the approved
   cutoff, and perform the public/admin smoke checks with external side effects
   disabled.
8. Point the stopped deployment at the validated database or perform the
   provider's reviewed atomic replacement procedure.
9. Start the matching public/admin images with destructive execution still
   disabled. Check health, login, timer reads/writes, rankings, messages,
   announcements, cleanup preview, and audit behavior.
10. Reopen traffic gradually, monitor errors and data invariants, and retain
    the replaced database until the rollback window closes.
11. If compromise was involved, revoke sessions, rotate affected database,
    admin, storage, and signing credentials, and review audit history. Restoring
    data alone does not remove an attacker's access.
12. Record actual data cutoff and recovery duration, notify affected users when
    appropriate, assign follow-ups, and hold a blameless review.

The exact provider command that replaces a production database belongs in the
deployment-specific TODO 21 record. It must not be hidden behind the ordinary
restore-drill command.

## Migration rollback decision

Migrations are embedded, transactional, forward-only `*.up.sql` files.
Never edit an applied migration, remove it from a deployed release, or falsify
`schema_migrations`.

Before a release containing migrations:

1. classify whether the previous application image remains compatible;
2. make and remotely verify a backup;
3. migrate a restored production-like copy and run both service checks; and
4. record the rollback decision point and expected data loss.

If release recovery is needed, choose one reviewed path:

- redeploy the previous image only when it was proven compatible with the new
  schema;
- add a new migration/application release that fixes the problem forward; or
- restore the complete pre-migration backup, accepting or reconciling every
  valid write after its recovery point.

Do not repeatedly run failed migrations or try an older image against an
untested schema.

## Incident-specific first actions

| Incident | Contain first | Normal recovery direction |
| --- | --- | --- |
| Accidental account deletion or cleanup | Disable cleanup/deletion and writes; preserve audit evidence | Decide whether impact justifies full recovery. There is no automatic per-user undelete. |
| Failed release or migration | Stop rollout and new writes; preserve failed version/logs | Compatible image rollback, fix forward, or approved pre-migration restore. |
| Database corruption/unavailability | Isolate the database and avoid repeated repair attempts | Provider failover/PITR or a verified backup into a replacement database. |
| Database/admin credential compromise | Revoke access, isolate services, preserve logs | Rotate credentials/sessions, review audit data, then restore only if integrity is in doubt. |
| Total host or volume loss | Protect backup credentials and declare outage | Rebuild known-good infrastructure and restore the newest approved off-host set. |
| Missing, stale, or corrupt backup | Keep destructive flags off and escalate | Find the newest independently valid copy; never report an unverified archive as usable. |

Stop and escalate when the recovery point is uncertain, checksums fail, the
required key is unavailable, migration compatibility is unknown, restored
invariants fail, or the proposed action would exceed approved data loss.

## Enabling destructive operations

Keep both deployment flags false until all of these are true:

- an automated backup completed and its off-host copy was checksum-verified;
- an isolated restore and public/admin smoke test succeeded;
- measured recovery point and time meet the approved objectives;
- running-timer handling and migration rollback were reviewed;
- failure/staleness alerts reached the responsible operator; and
- an owner recorded approval and the next drill date.

Then enable only the required flag, run an impact preview/dry run, observe the
first execution and audit events, and keep the documented disable procedure
ready. A stale or failed backup must warn operators immediately. Whether it
also automatically blocks future destructive jobs must be decided and tested
for the real deployment in TODO 21.
