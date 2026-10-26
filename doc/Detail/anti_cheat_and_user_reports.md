# Anti-cheat and user reports

This is a planned admin and moderation feature. It is intended to help the
administrator investigate unusual HabitReserve activity without treating every
unusual measurement as proof of cheating.

The current v2 timer already records action IDs, client-reported action times,
accepted boundaries, and retry receipts. Those receipts are pruned after 30
days and are not an append-only integrity history. The new admin user detail
view is an account summary; it does not yet include an Activity & integrity
sub-tab or a Reports workspace. Cleanup-status badges must remain separate from
the moderation states described below.

## What is recorded

The server should keep an append-only integrity log for relevant timer actions.
An entry may include the user, action/session ID, client-reported click
boundary, server-accepted boundary, session duration, detector name, severity,
threshold, explanation, request ID, and creation time. It must not contain
passwords, tokens, or unnecessary private-message content.

The log should support investigation of:

- unusually large reported durations;
- overlapping or otherwise impossible sessions;
- rapid client-clock changes;
- excessive action or heartbeat activity;
- duplicate concurrent actions; and
- repeated disagreement between client click boundaries and server-observed timing.

These signals are evidence. Detector thresholds should be configurable, and
detector failures must never change a user's balance or lock an account.

## Admin dashboard experience

The existing user detail view should gain an `Activity & integrity` sub-tab.
The current remove-user control stays separate from this tab. The sub-tab
shows the user's paginated timer log, integrity signals, current account
status, linked reports, and administrator review history.

The dashboard should also have a separate `Reports` tab for user-submitted
reports and internally generated integrity cases. It needs filters for status,
severity, assignee, user, and time range, plus safe notes and an append-only
history of every review decision.

Suggested statuses are `active`, `flagged`, `review_required`,
`locked_for_review`, `suspended`, and `restored`. A high-confidence configured
signal may settle and stop a running timer, prevent new timer actions, and put
the account into `locked_for_review`. The user must then wait for an
administrator to inspect the evidence and either restore/unlock the account,
dismiss the signal, confirm the finding, or escalate to suspension.

Locks and reports must be permission-checked, CSRF-protected, idempotent,
audited, and safe under retries or concurrent administrators. Automatic
deletion is not part of this feature.

## Design and implementation rules

All new admin pages, tables, status badges, review dialogs, and responsive
layouts must follow `doc/DESIGN.txt`. Keep privileged controls visually clear,
keyboard accessible, and separate from destructive account deletion.

The implementation should use paginated database queries and background,
retryable detector jobs. Low-confidence signals should be logged or flagged;
only configured high-confidence cases may trigger automatic review locks.
False-positive dismissal and administrator override are required parts of the
workflow.
