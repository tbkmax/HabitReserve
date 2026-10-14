# Automatic account cleanup

The public service records authenticated activity in `users.last_seen_at`. A
background job checks the database once per hour. Its policy is stored in
`account_auto_delete_policy`; automatic deletion is enabled by default and the
default threshold is 30 days. An owner can disable it or choose 30–3,650 days
in the private admin Policies page. This stored product policy is only one of
two required gates: the public service starts the deletion runner only when
the deployment setting `ACCOUNT_CLEANUP_EXECUTION_ENABLED=true`. That setting
defaults to false and must remain false until backup and restore are tested.

Every built-in demo account is protected automatically. Owners can also add
ordinary accounts to `account_auto_delete_whitelist` with a reason. Whitelisted
accounts are skipped even when they are older than the threshold. Removing an
entry is an explicit owner action and is audited in the same transaction.

Cleanup runs in one PostgreSQL transaction, re-checks the policy and whitelist,
deletes only eligible non-demo users, and writes an audit event for each
deleted account. Re-running the job is safe because deleted rows no longer
match. When the runner starts, it records a durable `account_cleanup` job with
running, succeeded, or failed state. The admin Jobs page can display this
history, but cannot yet retry or cancel a run. The admin preview endpoint
reports the current eligible count without
deleting anything. The Policies page separately reports whether deployment
configuration permits execution, so an enabled product policy cannot hide a
deployment lock.

The registration page reads the current database policy on each visit. It shows
the configured inactivity period when the policy is enabled and says when the
policy is off. If the policy cannot be read, it shows a neutral message without
claiming a specific number. The current day count is highlighted with the
site's breeze accent. The threshold is global: an admin change applies
to existing accounts as well as accounts registered afterward. Infrastructure
settings, credentials, and the separate admin service remain outside this
product policy.

The admin Users page shows each user ID and supports sorting by ID, creation
date, and status. The Policies page shows protected accounts and provides a
Remove button for ordinary whitelist entries; built-in demo accounts cannot be
removed from protection.

The current execution path has no warning or grace period: once both gates are
enabled, an eligible account is deleted on the next hourly run. The future
warning, grace, legal-hold, and recently-active-session protections in TODO 8.3
must be implemented before treating this as the complete planned policy.

Before the deployment execution flag is enabled, complete the off-host backup
and isolated restore drill in
[`database_backup_and_recovery.md`](database_backup_and_recovery.md), record
owner approval, and verify the backup-failure alert path. Deleted live rows are
removed through PostgreSQL cascades; historical backup copies remain only
until their approved retention period expires.
