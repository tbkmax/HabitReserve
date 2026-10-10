(go to `doc/Complete_TODO.md` only if the TODO mention about the older completed feature)

#### 5.1. Production avatar CDN
- [ ] Create a private object-storage bucket (Amazon S3, Cloudflare R2, or equivalent) and put a CDN in front of its read path
- [ ] Add authenticated endpoints that issue short-lived presigned uploads; allow only JPEG, PNG, and WebP and enforce separate avatar/banner file-size and dimension limits
- [ ] Upload directly from the browser to object storage with random immutable keys such as `users/{user_id}/avatars/{uuid}.webp` and `users/{user_id}/banners/{uuid}.webp`; never use the original filename as a storage key
- [ ] Add a finalize endpoint that verifies the uploaded object belongs to the authenticated user before updating `avatar_object_key` or `banner_object_key` in `user_settings`
- [ ] Decode and re-encode images server-side or in a worker, strip EXIF/location metadata, reject malformed or oversized images, and generate fixed avatar/banner variants
- [ ] Store only the object key and update/version metadata in PostgreSQL—not image bytes and not a permanent provider URL
- [ ] Serve versioned image variants through the CDN with long immutable cache headers; build the public CDN URL from trusted server configuration
- [ ] Swap the database key only after processing succeeds, then delete the previous object asynchronously so failed uploads cannot break the active profile image
- [ ] Add upload rate limits, authorization tests, content validation tests, default-image fallback, and cleanup for abandoned uploads
- [ ] only for avatar (icon) banner only can choose from default

#### 6.15 Forgot password feature
- [ ] add forgot password page in login
- [ ] (but we don't have email system....)

#### 7.0 Deploy Plan
- [ ] for: Terraform + Free Cloud Provider + Python (for generate variable and verify)
- [ ] use Python + boto3 for monitor and devops (check EC2, CloudWatch, auto reboot services), health check and warning
- [x] CI: GitHub Actions, in PR
- [ ] CD

##### 8.4 Docker and production rollout
- [ ] Add a production Compose example with no public PostgreSQL port, separate least-privilege database users where practical, internal-only admin networking, health checks, persistent volumes, and a reverse proxy exposing only the public service
- [ ] Keep the admin service deployable on a second host later for stronger isolation, but do not require a second machine for the first small production deployment
- [ ] Back up and test restore before enabling destructive admin actions or automatic deletion; record failed admin jobs and repeated admin login failures in local logs and the dashboard
- [ ] Add handler/store tests for authorization, CSRF, validation, audit creation, aggregate queries, system-message lifecycle, deletion safety, and failure/retry behavior
- [x] Write a focused document in `doc/` covering the trust boundary, Docker topology, access procedure, role permissions, auditable actions, recovery, and incident response (`doc/admin_operations.md`)


###### 8.5.1 Sign-in and shared browser behavior
- [x] Add a separate password-based admin sign-in flow that works locally; do not reuse an ordinary HabitReserve user session as an admin session and do not store admin tokens in `localStorage`
- [x] Use secure HTTP-only admin cookies, same-origin requests, and the server-provided CSRF mechanism for every state-changing request
- [ ] Handle loading, empty, success, validation, forbidden, expired-session, network-error, and retry states consistently; redirect to admin sign-in on an expired session without losing an unsaved form without warning
- [ ] Add an accessible confirmation dialog component that traps focus, closes safely with Escape, restores focus to its trigger, and clearly identifies the exact target and effect
- [x] Escape user and announcement content when rendering, avoid unsafe HTML insertion, and keep the admin Content Security Policy narrow

###### 8.5.2 Overview
- [ ] Add summary cards for total users, active/inactive users, completed work/play/total time, system announcements, and failed jobs; label completed-time totals so they are not confused with currently running timers
- [x] Show when dashboard data was last refreshed, provide manual refresh, and avoid second-by-second polling; later use a private event stream only for invalidation followed by an authoritative reload
- [ ] Make every summary useful without a chart first; add small accessible charts only where they clarify a trend and always provide the same values as text

###### 8.5.3 Users and account actions
- [ ] Add a paginated user table with server-side search, status filters, and columns for username, email, created time, last activity, account status, and completed HabitReserve totals
- [ ] Add a user detail page or side panel showing account state, relevant profile/settings, activity summary, deletion/whitelist state, and recent admin actions without exposing password hashes, tokens, or unnecessary private-message content
- [x] Add a read-only user detail dialog with profile, cleanup status, timer mode, completed totals, and whitelist state; keep permanent deletion as a separate owner-only review action
- [ ] Add suspend and restore controls that require a reason, show a review step, prevent duplicate submission, and display the authoritative server result
- [ ] Add a deletion flow that first loads an impact preview, then requires the administrator's re-authentication, reason, and typed target username; show the grace-period deadline and job status, and allow cancellation when policy permits
- [ ] Never remove a user row optimistically after a destructive request; show pending, completed, cancelled, or failed status returned by the server

###### 8.5.5 Policies, whitelist, jobs, and audit log
- [ ] Add an inactive-account policy form for warning, grace, and deletion periods, showing the current saved policy, safe allowed range, whether it is active, and whether a restart is required
- [ ] Add a searchable auto-delete whitelist with add/remove reason and confirmation; clearly mark protected demo/system/admin identities and prevent controls the current role cannot use
- [ ] Before saving a policy change, run and display the backend impact preview/dry run, including affected account count and next execution time, then require re-authentication for enabling deletion or making it more aggressive
- [ ] Add a jobs page showing job type, state, progress, created/started/finished times, retry count, and safe error summary, with permission-controlled retry or cancel actions
- [x] Record hourly cleanup runs as durable jobs and show their type, state, progress, timestamps, retry count, and safe error summary in a paginated read-only Jobs page
- [ ] Add a read-only, paginated audit table filterable by administrator, action, target, result, request ID, and time range; provide a detail view but no browser control to edit or delete audit records
- [x] Add a read-only, paginated Audit table with administrator, action, target, result, request ID, and UTC date filters


###### 8.5.7 User activity, integrity, and reports
- [ ] In the existing user detail view, add an `Activity & integrity` sub-tab beside the existing account/remove-user controls; keep the destructive remove-user action separate and clearly labeled
- [ ] Show a paginated, filterable user log containing timer actions, settled durations, client-reported click boundaries, server-accepted boundaries, session boundaries, active-device/session context, integrity signals, and the resulting account status; never show passwords, tokens, or unnecessary private-message content
- [ ] Store append-only integrity events with signal type, severity, observed values, thresholds, timestamps, related session/action IDs, detection explanation, and request/correlation ID so an administrator can understand why a user was flagged
- [ ] Detect and explain suspicious patterns such as huge durations, impossible or overlapping sessions, rapidly changing client clocks, excessive action/heartbeat activity, duplicate concurrent actions, and repeated client/server duration disagreement; treat each detector as evidence rather than automatic proof
- [ ] Add a separate `Reports` admin tab with user-submitted reports, anti-cheat-generated cases, status filters, severity, assignee, linked user/activity logs, administrator notes, and an append-only review history
- [ ] Add a user-facing report flow with category, description, optional context, rate limits, duplicate-report handling, safe text escaping, and a clear submitted/under-review/resolved/rejected status; do not reveal reporter identity or private investigation notes to the reported user
- [ ] Define account statuses for `active`, `flagged`, `review_required`, `locked_for_review`, `suspended`, and `restored`; make the state transition rules explicit and audit every transition
- [ ] When a high-confidence detector triggers automatic protection, settle and stop the running timer, prevent new timer actions while `locked_for_review`, preserve the evidence, notify the user that review is required, and never delete data automatically
- [ ] Let authorized administrators inspect the evidence, add a reason, dismiss a false positive, confirm the finding, manually lock an account, restore/unlock an account, or escalate to suspension; require confirmation and re-authentication for lock, unlock, or suspension actions
- [ ] Add idempotent detector jobs, deduplication keys, retry/error status, notification throttling, and a safe manual re-run path; detector failures must not lock users or alter timer totals
- [ ] Add backend and frontend tests for detector boundaries, false positives, concurrent actions, locked-user authorization, report permissions, pagination, escaping, audit records, duplicate submissions, retries, and restore/unlock behavior
- [ ] Follow `doc/DESIGN.txt` for every admin user-log, report, review, status, dialog, table, and responsive layout change; keep privileged controls visually distinct and accessible
- [ ] Write and maintain the easy implementation summary in `doc/anti_cheat_and_user_reports.md`

#### 9.3 Update system
- [x] Give the Windows client one authoritative version in the Git repository; use it for the app, Windows executable metadata, installer metadata and filename, and release tag. Reject mismatched versions in the release build.
- [ ] Publish the first signed, immutable Windows installer and checksums from `tbkmax/HabitReserve_Clients`. Its release workflow creates a draft with a fixed-name `latest.json` asset containing the version, installer URL, SHA-256 checksum, and release-notes URL; finish signing setup, clean-machine verification, and manual publication. Keep release files and update metadata off the HabitReserve Go server and database.
- [x] Let the Windows client check the public GitHub Release `latest.json` asset directly at launch and no more than once per day when automatic checks are enabled by default. Add a manual Check for updates button that works even when automatic checks are off. Ask before installing a newer version; do not silently install it.
- [x] Download the installer directly from the published release asset, verify its checksum and approved Windows code signature, then launch it after the app closes. Preserve user settings and sign-in across upgrades; handle offline checks and failed downloads safely.

#### 9.5 Create a windows installer for HabitReserve
- [ ] finish 9.3
- [ ] Finish the existing Inno Setup installer with the release version, publisher, architecture, and icon in Windows metadata and a versioned installer filename; sign and test the installer on a clean Windows machine.
- [x] Let users choose the program installation folder and preserve it on upgrades. Keep refresh tokens in Windows Credential Manager and user preferences in per-user storage so upgrades do not erase them; do not put those saved values in the program folder.
- [ ] Make installation and upgrades register one working Windows uninstall entry, and test uninstall behavior on a clean Windows machine.
- [x] Add a Download page and sidebar tab following `doc/DESIGN.txt`. Link directly to the public `tbkmax/HabitReserve_Clients` GitHub Releases page so GitHub serves the installer; do not add a HabitReserve download endpoint, proxy, or server-side redirect.

#### New system: level system
- [ ] This will lock DM or many other feature that people might create account just make the environments terrible
- [ ] Let admin dashboard can set the exp requirements to unlock add friends, DM feature
- [ ] level will growth with exp, and exp just total seconds (no matter is playing or working time)
- [ ] 

#### 11 Monthly Report
- [ ] in web, create a monthly report feature
- [ ] 

#### 20.1 Monitoring

#### 20.2 Connect to Database locally

#### 21 Final step before deploy (do later, before deploy) (check TODO 14 to 20 if require more detail about what already done and relate to this in completed TODO)
- [ ] Do not mark this section complete from local Docker testing. Run it later on the real public hostname after DNS, the publicly trusted TLS certificate, firewall rules, and certificate renewal are configured.
- [ ] Configure and verify every production network layer: give the host an intentional public route/address, allow inbound TCP 80 and 443 in the cloud firewall/security group and the VM operating-system firewall, restrict management access such as SSH to an operator IP or managed access service, and keep public inbound access to 8080, 8081, and 5432 closed. Test the result externally rather than only from inside the VM.
- [ ] SSH port 22 should either be restricted to current operator IP or replaced by the provider’s managed access mechanism. Admin access should continue through an SSH tunnel or private network.
- [ ] Confirm the deployed TODO 16 boundary before public exposure: terminate TLS at the configured trusted reverse proxy, confirm the Go public-service port is reachable only from that proxy/private network, confirm forwarded headers are overwritten at the proxy, and verify `X-Forwarded-Proto`, forwarded host, and forwarded client IP are trusted only when the direct peer is in the configured trusted-proxy CIDR
- [ ] Serve the public pages and `/api/` from the same external origin (same scheme, host, and port); do not enable wildcard, broad-subdomain, or credentialed cross-origin CORS without a new reviewed CORS/CSRF design
- [ ] Confirm the real deployment supplies a long cryptographically random `JWT_SECRET` from protected deployment secrets, rejects a missing value, keeps it stable between releases, and gives every public-service replica the same value so sessions and their session-bound CSRF tokens remain valid
- [ ] Verify the real hosting platform injects `DATABASE_URL`, `JWT_SECRET`, and other secrets from protected deployment storage; confirm they are absent from source, built images, application responses, and normal logs, then record and test the rotation procedure
- [ ] Verify the production PostgreSQL connection uses the provider-required TLS verification and provision separate least-privilege public/admin runtime roles plus a controlled migration credential or migration job; the local single-role Compose database is not evidence of this boundary
- [ ] Run the one-shot `bootstrap-owner` command against the production database, remove bootstrap credentials from the operator environment immediately afterward, and confirm normal admin startup rejects both an unbootstrapped database and lingering bootstrap values
- [ ] Keep `ADMIN_ENABLE_PERMANENT_DELETE` and `ACCOUNT_CLEANUP_EXECUTION_ENABLED` false until the backup/restore drill in TODO 19 succeeds; then verify the deployed values, dashboard-reported cleanup interlock, audit records, and rollback procedure before enabling either operation
- [ ] Redirect all public HTTP traffic to HTTPS before it reaches login or registration; after HTTPS is verified, enable an appropriate HSTS policy at the public reverse proxy
- [ ] Verify on the real HTTPS domain that `timebank_session` is `Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`, and host-only, and that `timebank_csrf` is `Secure`, JavaScript-readable, `SameSite=Strict`, `Path=/`, and host-only
- [ ] Configure the reverse proxy, CDN, and WAF to preserve `X-CSRF-Token`, `X-TimeBank-Browser`, and browser Fetch Metadata headers; do not cache `/api/`, authentication responses, responses containing `Set-Cookie`, or SSE routes
- [ ] Run a production CSRF smoke test: normal browser timer/settings/friend/message/logout writes succeed; missing, incorrect, and cross-session CSRF tokens return JSON `403`; a cross-site browser request is rejected; login/register without the browser marker are rejected; and Bearer-authenticated desktop writes still succeed without CSRF headers
- [ ] Test login, logout, session expiry, external-link navigation, desktop PKCE login, and at least one state-changing browser request through the real reverse proxy—not only against the container port—and record the verified deployment configuration using `doc/desktop_build_and_release.md`
- [ ] Produce the Windows executable and installer on a clean Windows machine or Windows CI runner from the same version tag as the server release; do not build desktop artifacts on the live Linux server VM
- [ ] Configure the release artifact with the real public HTTPS origin rather than the development `https://localhost` default. Keep the environment variable as a development/operator override, not an end-user installation requirement
- [ ] Do not package the development CA or any server TLS private key. Authenticode-sign the executable and installer with a separate Windows code-signing certificate, publish checksums, and verify the installed build on a clean Windows machine
- [ ] Before publishing any server container image, update or replace vulnerable dependencies and base packages until `scripts/verify_containers.sh` passes its Trivy gate with no fixable `HIGH` or `CRITICAL` findings and no end-of-life base operating system; retain the scan reports and resolved image digests as release evidence
- [ ] Select the real backup mechanism and storage provider, then record the production RPO/RTO, schedule, retention, incident owner/escalation path, data residency requirements, encryption/key-recovery owner, and restore authorization process.
- [ ] Configure automated PostgreSQL backups and, when the chosen RPO requires it, provider snapshots or WAL archiving/point-in-time recovery. Store copies off-host with encryption, restricted backup/restore identities, versioning or deletion protection, and monitoring independent of the application containers.
- [ ] Prove backup failure and staleness alerts reach the responsible operator, and verify the operator can recover the storage-encryption key and backup credentials through the documented break-glass path.
- [ ] Restore a real stored backup into an isolated production-like database, using the pinned application image and migration set, then complete the data-integrity and public/admin smoke checks without exposing the restored copy to normal users or external side effects.
- [ ] Rehearse at least a failed release/migration scenario and an accidental deletion/cleanup scenario. Record the recovery point chosen, expected data loss, measured RPO/RTO, validation evidence, reviewer approval, follow-up actions, and next drill date.
- [ ] Only after the real-host drill succeeds, explicitly enable `ADMIN_ENABLE_PERMANENT_DELETE` and/or `ACCOUNT_CLEANUP_EXECUTION_ENABLED`, confirm the dashboard reports the expected gates, run a dry-run/impact preview, observe the first execution and audit records, and keep the documented disable/rollback command ready.

#### 30 rename this project
- [x] Rename the product to HabitReserve to reflect its goal: helping users improve their habits by earning meaningful free time
- [ ] Complete formal trademark, app-store, package-name, social-handle, and domain clearance before public launch
- [x] Update the public web app, desktop client, admin service, release artifacts, icons, and documentation with the HabitReserve brand

#### 31 Export feature
- [ ] add export the current user's Time relate data (play work time, and charts)
- [ ] This is in settings page
- [ ] This is only for export time to local, in case some user want to switch to local or web end of services
- [ ] 

#### 40 change language
- [ ] add change language in left of top right's user icon, now only English option
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 50 Auto tracking (still think about this don't touch it right now) (window clients)
- [ ] This is a tab in installable HabitReserve program

#### 51 Add new big feature "Program"
- [ ] which make the timer that only use web timer as default time
- [ ] The tracking of specific program's time will separately display in this tab (for example: Krita total time 124 hr, Minecraft total time -521 hr....)
- [ ] 
