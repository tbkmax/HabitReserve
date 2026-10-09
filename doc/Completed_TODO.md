
#### 6.1
- [x] check this is done fully or not: let home page and charts page be usable even if without register and login just work as guest (stored only in the browser's local storage)
- [x] check this is done fully or not: build a profile page which shows: username, created at, do how many HabitReserve session, play time total, work time total, time total (in day, week, month), and also show charts here

#### 6.2
- [x] add the friends page which can show real time progress of friends, and by click friends can shows their profile
- [x] create a default demo friend for all user that have some fake data (in database level) (but in frontend should mark it as demo)
- [x] have friend delete feature (even for demo friends)
- [x] for the adding friends feature is in same tab in friends which it will have searching bar in top and without typing it will display the friends we have and typing will led to searching for new friends and this will also possible to display the friends user already have, but for non-friends search result it will show the icon of sending friends request and show profile, and if it is friends already will have show profile and a icon that show it is already friends, it is sending requirements to became friends, which should be accept to became friends. the looking of friends tab is like card type of each user (user icon + username + show profile button + add friend button/already friend unclickable button) (for the design look at doc/timebank_design.txt)

#### 6.3
- [x] add setting pages, that can: change pw, change username, change email, set on or off for allow to add friends
- [x] add ranking system that base on total time (work time - play time), try to design this ranking system possible to display in real time, and this ranking should be display in profile page in very clear places and update in real time. for counting total time should not consider about the time that timer still not stop. Also need to consider about if user reset. Also consider about the efficient of the server
- [x] have leader board page, that have 3 sub tab of: work time, play time, total time
- [x] This leader board page will display the overall ranking from all user (no matter it is public or private, the different of friend only and private is that other user can't go to their profile and add friends)
- [x] in this leader board it is like game ranking that will display each page 50 user and can change page, each one user in this rank will been show there work_time/play_time/total_time (this should all count there overall time not today or this week or this month)
- [x] make sure page follows doc/DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.4
- [x] Remove /hello and documentation relate to it
- [x] create a DM system, that will based on user setting of visibility of private/public/friend_only to chat with other user
- [x] this chat system should have feature that check user is read or not, and for not continuos conversation should have simple time stamp
- [x] have real time typing indication like Discord
- [x] This chat should not be a tab, should be a pop up screen when user open it
- [x] user can start a chat in friend tab (add a button to start open DM screen)
- [x] make sure page follows doc/DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.7 account delete feature
- [x] add account delete feature, can be delete in setting page, but in delete process should re-enter the user name as a final verify
- [x] read TODO 8, and prepare for let admin also can delete user (if no any permissions relate things, don't do anything and check this)
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.8 ask for username
- [x] make register also require to set a username, not like current one which take the user's name in email
- [x] for any design change should follow what in DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.10 account auto delete
- [x] add account auto delete for not active for 1 months, and mention this in register page (that 1 months can be change in admin dashboard, when admin set to more than 2 months, register page should not mention this) 
- [x] use the existing activity tracking and separate admin policy surface for the inactivity period
- [x] create a whitelist which will not be deleted overall, with owner controls in the admin service
- [x] protect default demo users from automatic deletion; system announcements remain durable records outside account cleanup
- [x] write a simple backend/server document in `doc/account_auto_delete.md`

#### 6.14 for users profile page that is not friends create a add friends button  
- [x] for users profile page that is not friends create a add friends button
- [x] for the user profile that is already friends, that same button should be change to remove friends button
- [x] write or update a extremely simple and backend server relate documentation that require to now into doc folder relate to this task


#### 6.11 Add a production system-announcement channel
- [x] Replace the fake Announcement friend/DM with a dedicated Updates page in the primary navigation
- [x] Keep announcements separate from users, profiles, friendships, presence, HabitReserve, and direct-message conversations
- [x] Make the user-facing feed read-only; publishing and lifecycle actions remain in the separately authenticated admin service
- [x] Store announcements and per-user read receipts durably in PostgreSQL so later registrations can see earlier published notices
- [x] Support draft, scheduled/published, expired, and cancelled lifecycle behavior; omit expiry for notices that must remain in the archive, such as end-of-service information
- [x] Show an independent unread badge for Updates without mixing it into friend-message counts
- [x] Render announcement bodies as text and document the public/admin boundary in `doc/announcements.md`

#### 6.12 Add Login detection and show is friends are online
- [x] show in friends tab's friends cards
- [x] have few conditions: online, offline(show how many day, more than 7 just show 7+)
- [x] use green color to show the word online, and gray color for offline
- [x] for the color and design show follow DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.13 Add a notification mark in friends tab if someone send DM to user
- [x] Add a notification mark in friends tab if someone send DM to user
- [x] in friends tab itself, the friends who send DM's Message button's right top should also have that mark
- [x] the color choice and design should be follow what in DESIGN.txt


#### 8. Admin and operations control plan
- [x] Use a hybrid administration model: keep product/user operations in a private web dashboard, while infrastructure, secrets, database credentials, TLS, backups, and deployment settings remain outside the application in environment variables and reviewed deployment configuration
- [x] For the initial Docker deployment, use one host rather than requiring a second server: run the public app, PostgreSQL, and a separate admin service/container on a private Docker network
- [x] Expose only the public app through the public reverse proxy; bind the admin service to localhost or a private network and use an SSH tunnel for the locally testable/default access path
- [x] Do not rely on an unlinked or hard-to-guess `/admin` URL for protection, and do not publish the admin port directly to the internet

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
- [x] Add read-only operational summaries first: user count, active/inactive account count, total completed work/play time, message counts, and recent job failures; use aggregate queries and pagination rather than loading all users
- [x] Connect Overview to aggregate account, settled work/play, message, announcement, and failed-job counts with a manual refresh timestamp; show recent cleanup failures in the paginated Jobs view
- [x] Add user lookup and account status controls; prefer suspend/restore and a deletion grace period over immediate permanent deletion
- [x] Queue owner-confirmed admin deletion after a seven-day grace period; restore can cancel it, and the admin job settles PostgreSQL cascades and records failures
- [x] Add durable system announcements stored in PostgreSQL with draft, scheduled/published, expired, and cancelled states; the public Updates feed periodically reloads authoritative data and any future SSE event must only invalidate that data
- [x] For the initial all-users audience, enforce the 2,000-character content limit, render text without HTML insertion, show an escaped preview, and require typed confirmation before immediate publication
  
##### 8.3 Runtime policy versus deployment configuration
- [x] Keep security- and infrastructure-critical settings outside the dashboard, including JWT/session secrets, database URL, admin network exposure, TLS, backup retention, cloud credentials, and Docker resource/network configuration; changing these requires a reviewed deployment

##### 8.5 Admin dashboard frontend
- [x] Add the initial admin frontend, navigation, authentication screen, and narrowly scoped API only after establishing the separate service, role checks, sessions, CSRF protection, and audit records
- [x] Keep the dashboard frontend with the private admin service and out of the public HabitReserve route table, sidebar, account menu, and static-file server; opening the public site must not reveal or provide a link to it
- [x] Keep the admin frontend in this repository, but separate it from the public frontend with this layout: existing public files remain in `web/pages/` and `web/static/`; admin HTML goes in `web/admin/pages/`; admin CSS and JavaScript go in `web/admin/static/css/` and `web/admin/static/js/`
- [x] Continue using vanilla HTML, CSS, and JavaScript with no frontend build step; a separate frontend repository is not needed unless the dashboard later has an independent team, release cycle, or technology stack
- [x] Add `cmd/admin/main.go` as the private admin service entry point with its own handler/router and static-file allowlist; keep `cmd/server/main.go` as the public HabitReserve service and never register admin pages, APIs, or static paths in its route table
- [x] Serve admin browser assets through a distinct path such as `/admin-static/`, not the public `/static/` path, and keep the admin login/session JavaScript separate from `web/static/js/account-nav.js`
- [x] Add serving-boundary tests proving that the public service returns not found for `/admin`, every admin page, `/admin-static/`, and files below `web/admin/`, while the private admin service serves only explicitly allowed admin files
- [x] Build separate public and admin runtime images/targets from the same repository for production: the public image should copy only public web assets, and the admin image should contain the admin binary/assets; run both containers on the same host/private Docker network without exposing the admin container publicly
- [x] Follow `doc/DESIGN.txt` and reuse the existing visual language where practical: near-black canvas, regular-weight type, mono uppercase labels, hairline cards/tables, pill controls, clear focus states, and responsive layouts
- [x] Create a dedicated admin shell with the signed-in administrator and role always visible, a session-expiry warning, logout, and navigation for Overview, Users, Announcements, Policies, Jobs, and Audit log
- [x] Render navigation and controls according to the administrator's permissions for clarity, while still requiring the server to authorize every page load and API action; hidden or disabled buttons are not an authorization boundary
- [x] the design should follow what in DESIGN.txt

###### 8.5.4 Announcements
- [x] Show delivery/publish status without claiming every user has read the message unless the backend provides authoritative receipt data

###### 8.5.6 Frontend verification
- [x] Test admin page/static-file serving separately and verify that the public server cannot serve admin pages or assets
- [x] Add browser-JavaScript tests for the new Overview, Jobs, Audit, and user-detail rendering, including text-only output for user-controlled fields and read-only support permissions
- [x] Keep a separate admin frontend cache version and update it when admin assets change; do not couple it to the public `frontendVersion` unless both asset sets changed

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


#### 9.2 On top Timer
- [x] for the HabitReserve program, it will contains a feature that can turn on or off, default will turn on
- [x] that this will create a always on top timer that shows activity time, and has 3 button under that timer
- [x] one button shows icons of start working, and another is start palying
- [x] and middle should have a stop buttons
- [x] also in the setting, user should be possible to set the shortcut key for working and playing (no need for stop, for play timer running, hit start play timer means stop, and when timer is still in that play timer counting and stop state hit paly timer will restart, but in stop play state hit work will start work timer. for work timer just opposite)
- [x] for this timer has 2 color, for playing time it is red, for working time it is blue-ish color
- [x] Design should follow what in DESIGN.txt
- [x] and for mouse hover without pressing ctrl, it will became Transparent (how Transparent can also be do in settings)
- [x] when mouse hover it with ctrl it will be clickable, and if user drag it can move where timer is
- [x] for open and close should store where user set position is in user's local

#### 9.Fix.1 clicking issues/ logic change
- [x] when mouse hover most of time it won't became clickable fast enough,
- [x] I expect when mouse on top of on-top timer(or any of button), it should be clickable if user holding ctrl key, and when user release it will became transparent, and holding ctrl again it will back to clickable again. But current one will require user to hold ctrl first and then moving mouse on to on-top timer, which is not expected
- [x] and sometime even user hold ctrl key it still will not became clickable
- [x] remove the black background color for timer itself, and make the font color changeable in settings
- [x] remove work stop and play button's word, for stop keep that square, for work and play just use color to separate it
- [x] also remove button's background color, just show a transparent background color when hover and click animation, don't let the button always have background color
- [x] remove "IDLE" word in on-top timer, user should be understand state by timer's color, even in stop state if it is work timer it should use work timer's color, same with play
- [x] there is timer lag when I click stop in the web, which the program timer will sync to correct time after around 10 seconds, fix this
- [x] Create a login page for this local program, which I expected user to login to start to using this program (also add register (just redirect user to register page in browser))
- [x] App should be useable only after login

#### 9.Fix.2 UI change
- [x] make the window of the program without that top bar, the windows size should not changeable, and minimize and close app button just do it like discord which don't use Windows' system's one, and no need to show the icon and "HabitReserve" on top. and make the color same as the background color of app itself
- [x]  design Home page better, create some space, reference what in Home page of HabitReserve web one in web folder, button's UI design and color should also similar to that (but as 9 mention is not aim to replicate web's one, so keep the design compress but not over simplify)
- [x]  add setting to let on-top timer be able to switch between the current one (activity time) or total time

#### 9.Fix.3 minor fix
- [x] remove Server URL in settings (This should be set based on deploy, do it like what production level do. Still make it possible to do local development, but don't let client can change it)
- [x] for the login feature in HabitReserve should not automatically login to the accounts that user login in browser, still ask user to login to the one they want to (the auto login, that every time login in automatically will remain same, the place to change in how user login in browser), also the process should like how Valorant's riot client's broswer login, which broswer should pop up a windwos said it is done and redirect back to program
- [x] in Home page should display user's name
- [x] there is still the time lag between when user press stop and the timer really stop (although that time itself will back to correct time)

#### 9.Fix.4 UI/Minor fix
- [x] in on-top timer tab, also add that user can hide the on-top timer's button (both start and stop) (default button is there)
- [x] in on-top timer tab, make Black outline width, Timer number size, Button icon size also the slider rather than number input
- [x] in on-top timer tab, let user can set weather they want to display hour, minute, second or not (make sure the number display in on-top timer will still maintain middle like what current one)
- [x] in on-top timer tab, add a button to reset all the setting to default one
- [x] check and fix why shortcut didn't works


#### 9.4 Icon
- [x] review both desktop app and web app's UI and the where icon should be put, should be consider in production level
- [x] List out all the size of icon need, and in production place where should I put the ico file at, and is that only one or need different resolution?
- [x] this is for HabitReserve program but also for browser to user, for windows also consider about the resolution issues that windows change size will make the icon blurs' one
- [x] is there any workflow and tools usually use in this case also mention it
- [x] write this requirements into icon.md into doc
- [x] check the icon files is place correctly
- [x] make sure web use these icon correctly
- [x] make sure desktop app use these icon correctly

#### 10 Only allow specific user to delete account
- [x] analyze what this change will affect current system
- [x] disable account delete feature for all account by default
- [x] let admin page that can set user to have account delete option appear
- [x] make sure there is no api that normal user can use to delete account manually
- [x] but the inactive auto deletion still work like what it is
- [x] create or update the documentation in doc folder relate to this changes

#### 14 rate limiting
- [x] Add rate limiting and abuse controls for registration, login, desktop authorization-code exchange, refresh-token use, and expensive search or message endpoints. Include account lockout or progressive delay without making user enumeration easier.
- [x] Implement this for the current single-public-server architecture with bounded in-memory limiter state, automatic stale-entry cleanup, and progressive login cooldowns rather than permanent account lockout
- [x] Until TODO 16 was complete, derive the client IP only from the direct socket address and do not trust forwarded client-IP headers; TODO 16 replaced this with explicit trusted-proxy resolution
- [x] Keep `/api/` rate-limit failures as JSON with status `429` and `Retry-After`; when a browser page request is rate limited, serve a simple accessible error page that follows `doc/DESIGN.txt`, including the near-black canvas, regular-weight type, mono uppercase label, hairline card, pill action, responsive layout, and clear focus state
- [x] This should achieve a production level settings
- [x] write a short documents about this in doc folder

#### 15 CSRF strategy
- [x] Add a deliberate CSRF strategy for every cookie-authenticated public state change. SameSite cookies help, but they are not a complete documented application-level CSRF policy. Keep Bearer-token desktop/API behavior separate from browser-cookie behavior. See `doc/csrf.md`.

#### 16 Reverse Proxy
- [x] Put the application behind HTTPS and a trusted reverse proxy. Define which proxy headers are trusted before using `X-Forwarded-Proto` to decide cookie security. Add forwarded-host and proxy trust documentation. The repository implementation uses Docker/Nginx; real-domain acceptance remains TODO 21.
- [x] Integrate TODO 14 rate limiting with the reverse proxy: accept a forwarded client IP only when the direct socket peer is in an explicitly configured trusted-proxy CIDR, reject or ignore malformed forwarding chains, and test that untrusted clients cannot spoof an address to bypass a limit

#### 17 Remove insecure production fallbacks
- [x] Remove insecure production fallbacks or fail closed when required values are missing
- [x] database credentials
- [x] JWT secret
- [x] admin bootstrap settings
- [x] destructive-operation flags
- [x] check the architecture related to this TODO is build for deploy ready level
- [x] write the TODO that can't complete in current stage into TODO 21
- [x] write the simple understandable documentation into doc folder

#### 18 Verify Docker images
- [x] Verify Docker images and Compose with a clean host
- [x] pin important image versions
- [x] run a vulnerability scan
- [x] add a non-root/read-only runtime posture where compatible

#### 19 Rollback and recovery procedures

##### 19.1 Define the recovery contract and scope
- [x] Inventory everything needed to recover the service: PostgreSQL data, the exact public/admin image versions, deployment configuration, secret references, TLS/domain dependencies, and any future avatar/banner object storage. Treat in-memory SSE/typing state as disposable and do not put secrets inside database backup archives.
- [x] Define the required owner, recovery point objective (maximum acceptable data loss), recovery time objective (maximum acceptable outage), backup frequency, retention periods, restore-drill frequency, and restore authorization fields. Record their real production values in TODO 21 once the host/provider is selected.
- [x] State that the current recovery unit is the complete PostgreSQL database. A full restore must not be presented as a safe per-user undelete because it would replace changes made by every user after the backup time.
- [x] Resolve the current deletion-policy mismatch by narrowing the operator release gate: `DELETE /api/me/account` remains immediate and individually irreversible, while admin permanent deletion and automatic cleanup remain interlocked until production recovery proof succeeds.
- [x] Define which incidents the runbook covers: database/volume loss, database corruption, accidental deletion or cleanup, a failed migration or incompatible release, compromised database/admin credentials, a lost host, and missing/corrupt/stale backups.

##### 19.2 Build a safe, portable backup path
- [x] Add a version-controlled backup command/script and Make target that create a transactionally consistent PostgreSQL logical backup without exposing the database publicly. Use the PostgreSQL 16 client compatible with the pinned database image and a format that `pg_restore` can inspect and selectively validate.
- [x] Make the backup output location explicit and separate from the `pgdata` volume. Refuse unsafe/ambiguous paths, create files with restrictive permissions, clean partial output on failure, and never print database passwords or complete connection URLs.
- [x] Give every backup a UTC timestamp and manifest containing the backup format, PostgreSQL version, database name, creation time, application/image or Git revision when known, applied `schema_migrations`, and archive size. Generate a SHA-256 checksum and verify the archive can be listed before reporting success.
- [x] Account for database roles needed by the chosen deployment without copying reusable credentials into the repository or ordinary logs. Support a dedicated read-only backup identity and keep restore/destructive credentials separate.
- [x] Document that a backup stored only on the database host or Docker volume is not sufficient. Define encrypted off-host storage, access control, key recovery, immutability/versioning where available, and protection against an attacker deleting both the database and its backups; configure the selected provider in TODO 21.
- [x] Add a retention/pruning procedure with recent/daily/weekly/monthly classes. Make pruning operate only on the configured backup location, preserve the newest known-good backup, log what it removes, and default to a dry run.
- [x] Add scheduler guidance and status monitoring for last successful backup time, age, size, checksum/list validation, upload result, and repeated failures. Backup failure must be visible to an operator and must not silently enable destructive features.

##### 19.3 Build the restore and rollback path
- [x] Add a restore-drill command/script that defaults to a new isolated database/volume and refuses to overwrite the configured live database. A production overwrite requires the separate, explicit break-glass procedure rather than a convenient default flag.
- [x] Add restore preflight checks for manifest/checksum validity, supported PostgreSQL major version, minimum available space, generated credentials, isolated database identity, recorded service images, and the migration set needed to read the restored schema.
- [x] Document the production restore sequence: declare the incident, disable public/admin writes and cleanup, preserve logs/audit evidence, take a last-chance backup when safe, select and verify the restore point, restore while services are stopped, validate data, then reopen traffic deliberately.
- [x] Document and implement the isolated-drill path for settling running HabitReserve intervals at an operator-approved cutoff so outage time is not accidentally counted.
- [x] Treat migrations as forward-only. Never edit an applied migration or delete/falsify `schema_migrations`; each migration remains transactional, but a committed migration is recovered by a compatible application rollback, a new fix-forward migration, or a full pre-migration database restore.
- [x] Before every release containing migrations, require backward-compatibility classification, a verified backup, migration testing against a restored production-like copy, and a rollback decision point. Do not automatically start an older binary against a schema it was not tested to support.
- [x] Document the data-loss tradeoff of restoring a pre-release backup: all valid writes after that recovery point are lost unless a reviewed reconciliation/PITR method can preserve them. Require operator approval and record the chosen cutoff.
- [x] After suspected compromise, include separate containment steps for revoking admin/public sessions, rotating affected credentials and signing secrets, and reviewing audit records; do not assume restoring data removes an attacker's access.

##### 19.4 Verify recovery rather than only creating archives
- [x] Create representative integration-test data covering users/settings, password hashes, HabitReserve state and completed sessions, leaderboard totals, friendships, direct messages/read state, presence rows, desktop sessions, administrators/sessions/audit events, announcements/reads, and cleanup policy/whitelist data.
- [x] Add an automated local drill that backs up the representative database, restores it into an isolated clean database, and verifies the migration list, key row counts, constraints, sequences, and application-level invariants. The drill never uses the normal development or production database as its restore target.
- [x] Start the public and admin services against the restored database and smoke-test health, public/admin authentication, safe reads/writes, timer state, rankings, messages, announcements, and cleanup preview while destructive execution remains disabled.
- [x] Test negative paths: a corrupted archive or checksum mismatch is rejected, a failed restore does not report success, missing credentials fail closed, and cleanup is restricted to named recovery services and timestamped backup sets.
- [x] Record backup duration, archive size, restore/validation duration, and the restored-data cutoff so the production drill can compare them with the approved RPO/RTO and assign follow-ups.
- [x] Generate non-secret drill evidence containing date, source/target identifiers, backup/checksum identifiers, application and PostgreSQL versions, validation results, duration, reviewer/RPO/RTO placeholders, and next-due placeholder. Ignore archives/evidence by default and never commit real production data or credentials.

##### 19.5 Incident response and operator documentation
- [x] Write `doc/database_backup_and_recovery.md` in simple operator-focused language with prerequisites, normal backup, safe isolated restore drill, production recovery, validation, rollback decision tree, retention, troubleshooting, and warnings for destructive commands.
- [x] Add an incident checklist covering detection, severity/owner assignment, write freeze and cleanup interlocks, evidence preservation, containment, internal/user communication, recovery choice, validation, controlled reopening, monitoring, and a blameless post-incident review.
- [x] Define incident-specific decision trees for accidental account deletion/cleanup, failed deployment or migration, database corruption/unavailability, credential compromise, and total host/volume loss. Include clear stop/escalation conditions instead of encouraging repeated destructive retries.
- [x] Cross-link the runbook from `README.md`, `doc/admin_operations.md`, `doc/account_deletion.md`, `doc/account_auto_delete.md`, `doc/production_configuration.md`, and the release/migration guidance. Keep the short user-facing explanation separate from the detailed operator procedure.
- [x] Add automated backup/restore, manifest, corruption, retention-dry-run, database-invariant, and application smoke checks. Expose them as `make database-recovery-test`; wiring that target into pull-request CI remains in TODO 20.

##### 19.6 Deployment-readiness gate
- [x] Review the finished design against the private-network Compose topology: backup/restore tooling does not publish PostgreSQL, weaken the read-only/non-root application containers, store archives inside `pgdata`, or give the safe drill a live-database overwrite mode.
- [x] Preserve `ADMIN_ENABLE_PERMANENT_DELETE=false` and `ACCOUNT_CLEANUP_EXECUTION_ENABLED=false` as defaults, and document that they remain false until off-host checksum proof, an isolated production-like restore, accepted RPO/RTO, and owner approval are recorded in TODO 21.
- [x] Make latest-backup age/checksum status and restore-drill evidence visible through operator commands without exposing storage credentials or backup contents. Stale/corrupt backups fail the status command; the real deployment must decide in TODO 21 whether that also blocks later destructive jobs automatically.
- [x] Move provider-, domain-, credential-, alert-delivery, and real-host-only proof to the TODO 21 subsection below; TODO 19 completion represents the implemented safe tooling/runbook, not production recovery sign-off.

#### 20 CI on every pull request
- [x] formatting,
- [x] tests,
- [x] vet,
- [x] JavaScript tests,
- [x] desktop tests,
- [x] Docker build/config validation,
- [x] isolated PostgreSQL backup/restore integration test (`make database-recovery-test`),
- [x] dependency checks,
- [x] secret scanning.