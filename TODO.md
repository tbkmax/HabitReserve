(go to `doc/Complete_TODO.md` only if the TODO mention about the older completed feature)

### 5. Deployment (when you want to put it online)
- [x] Create a `Dockerfile`
- [x] Learn how to run it with Docker
- [ ] Later: deploy to a free/cheap platform (oracle free tier)

#### 5.1. Production avatar and profile-banner CDN
- [ ] Create a private object-storage bucket (Amazon S3, Cloudflare R2, or equivalent) and put a CDN in front of its read path
- [ ] Add authenticated endpoints that issue short-lived presigned uploads; allow only JPEG, PNG, and WebP and enforce separate avatar/banner file-size and dimension limits
- [ ] Upload directly from the browser to object storage with random immutable keys such as `users/{user_id}/avatars/{uuid}.webp` and `users/{user_id}/banners/{uuid}.webp`; never use the original filename as a storage key
- [ ] Add a finalize endpoint that verifies the uploaded object belongs to the authenticated user before updating `avatar_object_key` or `banner_object_key` in `user_settings`
- [ ] Decode and re-encode images server-side or in a worker, strip EXIF/location metadata, reject malformed or oversized images, and generate fixed avatar/banner variants
- [ ] Store only the object key and update/version metadata in PostgreSQL—not image bytes and not a permanent provider URL
- [ ] Serve versioned image variants through the CDN with long immutable cache headers; build the public CDN URL from trusted server configuration
- [ ] Swap the database key only after processing succeeds, then delete the previous object asynchronously so failed uploads cannot break the active profile image
- [ ] Add upload rate limits, authorization tests, content validation tests, default-image fallback, and cleanup for abandoned uploads

### 6. More

#### 6.6 change language
- [ ] add change language in left of top right's user icon, now only English option
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.15 Forgot password feature
- [ ] add forgot password page in login
- [ ] (but we don't have email system....)

#### 7.0 Deploy Plan
- [ ] for: Terraform + Free Cloud Provider + Python (for generate variable and verify)
- [ ] use Python + boto3 for monitor and devops (check EC2, CloudWatch, auto reboot services), health check and warning
- [x] CI: GitHub Actions, in PR
- [ ] CD

#### 8. Admin and operations control plan
- [x] Use a hybrid administration model: keep product/user operations in a private web dashboard, while infrastructure, secrets, database credentials, TLS, backups, and deployment settings remain outside the application in environment variables and reviewed deployment configuration
- [x] For the initial Docker deployment, use one host rather than requiring a second server: run the public app, PostgreSQL, and a separate admin service/container on a private Docker network
- [x] Expose only the public app through the public reverse proxy; bind the admin service to localhost or a private network and use an SSH tunnel for the locally testable/default access path
- [x] Do not rely on an unlinked or hard-to-guess `/admin` URL for protection, and do not publish the admin port directly to the internet
- [ ] Reuse the Go domain/store layer where practical, but give the admin service a separate entry point, route table, authentication policy, and narrowly scoped database access so public-route mistakes cannot expose admin handlers

##### 8.1 Admin identity and authorization
- [x] Create admin identities out of band; never allow public admin registration or promotion from ordinary account settings
- [x] Keep administrator identities and sessions separate from public users; bootstrap one owner explicitly, provide an out-of-band password-reset command, and revoke that administrator's sessions on reset
- [x] Use the existing `support`, `moderator`, and `owner` roles for current writes: support is read-only, moderator/owner can manage announcements, and owner can delete users and manage the inactivity policy/whitelist; enforce these checks on the server as well as in the browser
- [x] Use a separate admin cookie session (default 30 minutes), HTTP-only and SameSite Strict cookies, CSRF checks for state-changing routes, IP login rate limits, and password re-authentication for the current permanent-delete action; keep local sign-in independent of external identity services
- [x] Store audit events with actor, action, target, result, reason, request ID, and timestamp; audit bootstrap/reset and current successful database mutations in the same transaction, and record login success/failure and failed deletion attempts
- [x] Define a central capability matrix for every existing admin read and write route and planned suspend, job, and integrity actions; deny unknown roles/capabilities by default, use the same capabilities in `/api/session` and navigation, and test every role/action combination
- [x] Set safe bounds for `ADMIN_SESSION_TTL` and complete the HTTPS access contract for the SSH-tunnel/browser path: the cookie currently sets `Secure` only on HTTPS requests; require an HTTPS origin and `Secure` cookie for deployed access, with any local HTTP exception explicitly scoped and tested
- [x] Define which sensitive reads, denied attempts, logout/reauthentication, and mutations require audit records; make successful sign-in fail closed if its audit write fails, keep each successful mutation and its audit write atomic, and never record passwords, tokens, or private-message bodies
- [x] Extend handler/store tests for unknown roles, permission denials, cookie flags over HTTP/HTTPS, expiry and revocation, CSRF, login limits, re-authentication, audit-write failures, and audit completeness before adding more privileged actions

##### 8.2 Dashboard scope
- [ ] Add read-only operational summaries first: user count, active/inactive account count, total completed work/play time, message counts, and recent job failures; use aggregate queries and pagination rather than loading all users
- [x] Connect Overview to aggregate account, settled work/play, message, announcement, and failed-job counts with a manual refresh timestamp; show recent cleanup failures in the paginated Jobs view
- [ ] Add user lookup and account status controls; prefer suspend/restore and a deletion grace period over immediate permanent deletion
- [ ] Make permanent deletion an explicit, re-authenticated action with a typed confirmation, recorded reason, preview of affected data, and asynchronous cleanup that keeps related rows and uploaded objects consistent
- [x] Add durable system announcements stored in PostgreSQL with draft, scheduled/published, expired, and cancelled states; the public Updates feed periodically reloads authoritative data and any future SSE event must only invalidate that data
- [x] For the initial all-users audience, enforce the 2,000-character content limit, render text without HTML insertion, show an escaped preview, and require typed confirmation before immediate publication
- [ ] Add scoped announcement audiences only with an explicit authorization and targeting design; keep `all` as the only supported audience until then

##### 8.3 Runtime policy versus deployment configuration
- [ ] Treat account inactivity/auto-delete as a product policy that may be managed in the dashboard, but validate safe bounds, audit every change, and show the number of accounts currently affected before activation
- [ ] Implement inactivity cleanup as a scheduled, idempotent background job with warning and grace periods, dry-run/report mode, retry tracking, and protection for admins, legal holds, and recently active sessions
- [ ] Add separately scoped, safe anti-cheat policy settings for suspicious-duration thresholds, overlap detection, clock-drift tolerance, excessive-activity thresholds, automatic lock behavior, and review expiry; show an impact preview before enabling automatic locks
- [x] Keep security- and infrastructure-critical settings outside the dashboard, including JWT/session secrets, database URL, admin network exposure, TLS, backup retention, cloud credentials, and Docker resource/network configuration; changing these requires a reviewed deployment
- [ ] Document which settings are live-reloaded and which require restart; do not store secrets in the general application-settings table

##### 8.4 Docker and production rollout
- [ ] Add a production Compose example with no public PostgreSQL port, separate least-privilege database users where practical, internal-only admin networking, health checks, persistent volumes, and a reverse proxy exposing only the public service
- [ ] Keep the admin service deployable on a second host later for stronger isolation, but do not require a second machine for the first small production deployment
- [ ] Back up and test restore before enabling destructive admin actions or automatic deletion; record failed admin jobs and repeated admin login failures in local logs and the dashboard
- [ ] Add handler/store tests for authorization, CSRF, validation, audit creation, aggregate queries, system-message lifecycle, deletion safety, and failure/retry behavior
- [x] Write a focused document in `doc/` covering the trust boundary, Docker topology, access procedure, role permissions, auditable actions, recovery, and incident response (`doc/admin_operations.md`)

##### 8.5 Admin dashboard frontend
- [x] Add the initial admin frontend, navigation, authentication screen, and narrowly scoped API only after establishing the separate service, role checks, sessions, CSRF protection, and audit records
- [x] Keep the dashboard frontend with the private admin service and out of the public HabitReserve route table, sidebar, account menu, and static-file server; opening the public site must not reveal or provide a link to it
- [x] Keep the admin frontend in this repository, but separate it from the public frontend with this layout: existing public files remain in `web/pages/` and `web/static/`; admin HTML goes in `web/admin/pages/`; admin CSS and JavaScript go in `web/admin/static/css/` and `web/admin/static/js/`
- [x] Continue using vanilla HTML, CSS, and JavaScript with no frontend build step; a separate frontend repository is not needed unless the dashboard later has an independent team, release cycle, or technology stack
- [x] Add `cmd/admin/main.go` as the private admin service entry point with its own handler/router and static-file allowlist; keep `cmd/server/main.go` as the public HabitReserve service and never register admin pages, APIs, or static paths in its route table
- [x] Serve admin browser assets through a distinct path such as `/admin-static/`, not the public `/static/` path, and keep the admin login/session JavaScript separate from `web/static/js/account-nav.js`
- [x] Add serving-boundary tests proving that the public service returns not found for `/admin`, every admin page, `/admin-static/`, and files below `web/admin/`, while the private admin service serves only explicitly allowed admin files
- [x] Build separate public and admin runtime images/targets from the same repository for production: the public image should copy only public web assets, and the admin image should contain the admin binary/assets; run both containers on the same host/private Docker network without exposing the admin container publicly
- [ ] Share only presentation primitives that contain no authentication or privileged behavior; if common CSS tokens/components are extracted later, package or copy them deliberately so neither service must expose the other service's static directory
- [x] Follow `doc/DESIGN.txt` and reuse the existing visual language where practical: near-black canvas, regular-weight type, mono uppercase labels, hairline cards/tables, pill controls, clear focus states, and responsive layouts
- [x] Create a dedicated admin shell with the signed-in administrator and role always visible, a session-expiry warning, logout, and navigation for Overview, Users, Announcements, Policies, Jobs, and Audit log
- [x] Render navigation and controls according to the administrator's permissions for clarity, while still requiring the server to authorize every page load and API action; hidden or disabled buttons are not an authorization boundary
- [x] the design should follow what in DESIGN.txt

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

###### 8.5.4 Announcements
- [ ] Add an announcement list with status and audience filters plus clear draft, scheduled, published, expired, and cancelled labels
- [ ] Add an editor for message content, audience, publish time, and expiry time with validation, character limits, saved-draft state, and an accurate escaped preview matching the user-facing Updates display
- [ ] Require a final confirmation for publish-to-all, show the affected audience estimate, and prevent editing a published record in ways that would hide its audit history; use a new revision when necessary
- [x] Show delivery/publish status without claiming every user has read the message unless the backend provides authoritative receipt data

###### 8.5.5 Policies, whitelist, jobs, and audit log
- [ ] Add an inactive-account policy form for warning, grace, and deletion periods, showing the current saved policy, safe allowed range, whether it is active, and whether a restart is required
- [ ] Add a searchable auto-delete whitelist with add/remove reason and confirmation; clearly mark protected demo/system/admin identities and prevent controls the current role cannot use
- [ ] Before saving a policy change, run and display the backend impact preview/dry run, including affected account count and next execution time, then require re-authentication for enabling deletion or making it more aggressive
- [ ] Add a jobs page showing job type, state, progress, created/started/finished times, retry count, and safe error summary, with permission-controlled retry or cancel actions
- [x] Record hourly cleanup runs as durable jobs and show their type, state, progress, timestamps, retry count, and safe error summary in a paginated read-only Jobs page
- [ ] Add a read-only, paginated audit table filterable by administrator, action, target, result, request ID, and time range; provide a detail view but no browser control to edit or delete audit records
- [x] Add a read-only, paginated Audit table with administrator, action, target, result, request ID, and UTC date filters

###### 8.5.6 Frontend verification
- [x] Test admin page/static-file serving separately and verify that the public server cannot serve admin pages or assets
- [ ] Add browser-JavaScript tests for permission-based rendering, pagination/filter state, output escaping, CSRF submission, expired sessions, confirmation dialogs, duplicate-submit prevention, and non-optimistic destructive actions
- [x] Add browser-JavaScript tests for the new Overview, Jobs, Audit, and user-detail rendering, including text-only output for user-controlled fields and read-only support permissions
- [ ] Manually verify keyboard-only use, screen-reader labels/status announcements, focus behavior, narrow mobile layout, large tables, slow requests, failed requests, and all read-only/disabled permission states
- [x] Keep a separate admin frontend cache version and update it when admin assets change; do not couple it to the public `frontendVersion` unless both asset sets changed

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

##### 8.6 Optional external production integrations
- [ ] After the complete admin system works and is tested locally, optionally evaluate hosted MFA/SSO, a managed VPN, a cloud secret manager, and external alert delivery as one production-hardening task; these integrations must not block local development or be required by the initial admin implementation

#### 9 Add a installable HabitReserve client (HabitReserve) (Window)
- [x] Decide to use Python (qt6) or Go for this program (I assume this type of program will be easier to implement with python)
- [x] This program is aim for tracking which app user are using, which automatically start working timer or playing timer, and display the current timer on top
- [x] Now just only focus on Windows version
- [x] read project structure and place files like production level, if it is better to start a repo, tell me
- [x] This is not aim to put all what in browser to this program, this program will have like home page which let user start working, playing, stop. but will not have no matter charts or friends, or announcements feature
- [x] will have its own setting page (not include change user name or account relate setting in local one)
- [x] Read TODO 10, which prepare for connect to the "Program" feature
- [x] Will have tab that use for display a always on top Timer
- [x] This app also only have login (let user login from browser), and should not require user to signin every time
- [x] The UI design need to follow doc/DESIGN.txt
- [x] Auto tracking is a feature will implement later not now
- [x] write a extremely simple documentation that require to know into doc folder relate to this task

#### 9.1 Auto tracking (still think about this don't touch it right now)
- [ ] This is a tab in installable HabitReserve program
- [ ] 

#### 9.3 Update system
- [ ] design a system in HabitReserve program (local python client) that can check and update from server, (in this case should we build another server for this purpose or just create in main server? do what pro will do)
- [ ] create the necessary version system for this update system
- [ ] add in system that user can allow auto update or not (default auto update is onm, and a button for user to manual check update, if there is newer ask user if they want to update or not)
- [ ] This system also require to create a version system that also will use in 9.5


#### 9.5 Create a windows installer for HabitReserve
- [ ] finish 9.3
- [ ] it should write in .ps1 or other type of scripts and pu into scripts
- [ ] the installer itself should follow what production level do, which have version and every necessary things in name
- [ ] let user possible to choose the folder they want to install, and all the files include the saving files should store in that folder
- [ ] add a uninstaller for that, like any other complete windows program which user can uninstaller from windows side
- [ ] also include correct icon
- [ ] in web client, add a tab call Download, which allow user to download the windows installer, should follow DESIGN.txt in doc folder

#### 10 Add new big feature "Program"
- [ ] which make the timer that only use web timer as default time
- [ ] The tracking of specific program's time will separately display in this tab (for example: Krita total time 124 hr, Minecraft total time -521 hr....)
- [ ] 

#### New system: level system
- [ ] This will lock DM or many other feature that people might create account just make the environments terrible
- [ ] Let admin dashboard can set the exp requirements to unlock add friends, DM feature
- [ ] level will growth with exp, and exp just total seconds (no matter is playing or working time)
- [ ] 

#### 11 Monthly Report
- [ ] in web, create a monthly report feature
- [ ] 

#### 12 User reports and anti-cheat review system
- [ ] Treat this as a separate report/review feature from the monthly personal report: users can submit reports, and the system can create internal integrity cases from suspicious activity
- [ ] Add a report queue in the admin dashboard with new, triaged, under-review, resolved, dismissed, and escalated states; support pagination, filters, assignment, severity, administrator notes, and a complete review history
- [ ] Link every case to the reported account and its relevant activity log entries, timer sessions, client/server timing observations, detector name, evidence snapshot, and audit events without exposing secrets
- [ ] Add detector rules for huge durations, impossible overlaps, rapidly changing clocks, excessive activity, duplicate concurrent actions, and repeated client/server disagreement; make thresholds configurable through the admin policy surface
- [ ] Use a confidence-based response: record a low-confidence signal, flag medium-confidence activity for review, and automatically settle/stop the timer and move the account to `locked_for_review` only for configured high-confidence cases
- [ ] Require administrator review before unlocking an automatically locked account; allow dismissal of false positives, confirmation of abuse, manual lock/suspend, restore/unlock, and escalation, each with a required reason and append-only audit event
- [ ] Add a user-facing status page/message explaining that activity is under review, what actions are unavailable, how to submit context or appeal, and whether the case is pending, resolved, dismissed, or escalated; do not expose detection heuristics that make abuse easier
- [ ] Make all lock, unlock, suspend, report, and review actions idempotent, permission-checked, CSRF-protected, rate-limited where applicable, and safe under retries or concurrent administrators
- [ ] Follow `doc/DESIGN.txt` for the report queue, activity-log sub-tab, status badges, review dialogs, responsive tables, and all new pages
- [ ] Write or update the easy backend/admin summary in `doc/anti_cheat_and_user_reports.md`

#### 13 Cache
- [ ]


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
