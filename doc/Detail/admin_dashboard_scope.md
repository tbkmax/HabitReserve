# Admin dashboard scope

This is the short guide to the private dashboard's Overview, Users, Jobs, and
Announcements features. The dashboard runs in the separate admin service; the
public website has no admin routes.

## What changed for 

- Overview already had the requested aggregate metrics and manual refresh.
- User lookup already existed; the new work added account status, suspend and
  restore controls, and a seven-day admin deletion request instead of immediate
  admin deletion.
- The admin deletion worker now records its runs in Jobs and deletes due
  accounts in database transactions.
- Announcements already supported durable all-users notices. The audience
  stays all-users until a scoped targeting design is approved.

## What an administrator can see

| Area | Current behavior |
| --- | --- |
| Overview | Counts users, active/inactive accounts, completed work/play time, direct messages, announcements, and failed jobs. Refresh is manual. |
| Users | Searches and pages through accounts. Details show profile, last activity, settled timer totals, cleanup status, and account status. |
| Jobs | Pages through recorded cleanup and admin deletion runs, including failures. |
| Announcements | Stores drafts and scheduled, published, expired, or cancelled notices in PostgreSQL. The public Updates feed reloads the saved records. |

**Active/inactive** on Overview means recent activity under the saved inactivity
threshold. It does not mean an account is suspended. On Users, **Cleanup status**
describes inactivity-cleanup protection, while **Account status** says active,
suspended, or deletion pending. Completed time excludes a running interval until
it is settled.

## Account actions

| Role | Allowed actions |
| --- | --- |
| Support | Read Overview, Users, Jobs, and announcements. |
| Moderator | Suspend or restore an ordinary account with a reason; manage all-users announcements. |
| Owner | All moderator actions, plus request deletion and cancel a pending deletion by restoring the account. |

Suspension stops and settles a running timer, blocks new public logins and API
requests, and prevents desktop refresh. Existing private event streams close on
their next update or keepalive. Restore reopens access. Both actions require a
reason and create an audit record. Demo accounts cannot be suspended or deleted.

An owner must review the counts of affected sessions, friendships, messages,
and stored avatar/banner objects before requesting deletion. The request also
requires the exact username, a reason, administrator password re-entry, and
CSRF validation. It immediately blocks account access and sets a **seven-day
deadline**. The owner can cancel before the background job commits by restoring
the account. The admin service checks for due requests at startup and hourly;
successful database deletion and its audit record commit together. This admin
flow is separate from the immediate self-deletion option in public Settings.

`ADMIN_ENABLE_PERMANENT_DELETE` defaults to `false`. Keep it off until backup
and restore have been verified. Accounts with stored avatar or banner object
keys remain queued and produce a failed job: the repository has no external
object-deletion adapter yet, so the job preserves those accounts and objects.

## Announcements

The only supported audience is **all signed-in users**. Content is limited to
2,000 characters and is rendered as text. The admin editor shows an escaped
preview and requires a typed confirmation before immediate publication. Scoped
audiences need an explicit authorization and targeting design before they are
added.

## Checks before deployment

Go tests, Go vet, and browser JavaScript tests cover the handler and UI paths.
The new account-status migration and deletion SQL have not been run against a
live PostgreSQL instance in this workspace. Apply migration `000019` to a
disposable restored database and check suspension, timer settlement, restore,
the seven-day deadline, due deletion, and failure handling before enabling the
deletion flag.

See [admin operations](admin_operations.md) for roles, access, and recovery,
[account deletion](account_deletion.md) for the public/admin distinction,
[announcements](announcements.md) for feed behavior, and
[production configuration](production_configuration.md) for deployment flags.
