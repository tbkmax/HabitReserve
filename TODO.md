
### 5. Deployment (when you want to put it online)
- [x] Create a `Dockerfile`
- [x] Learn how to run it with Docker
- [ ] Later: deploy to a free/cheap platform (Railway, Fly.io, Render, VPS…)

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

#### 6.1
- [x] check this is done fully or not: let home page and charts page be usable even if without register and login just work as guest (stored only in the browser's local storage)
- [x] check this is done fully or not: build a profile page which shows: username, created at, do how many time bank session, play time total, work time total, time total (in day, week, month), and also show charts here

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

#### 6.6 change language
- [ ] add change language in left of top right's user icon, now only English option
- [ ] 
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.7 account delete feature
- [x] add account delete feature, can be delete in setting page, but in delete process should re-enter the user name as a final verify
- [x] read TODO 8, and prepare for let admin also can delete user (if no any permissions relate things, don't do anything and check this)
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.8 ask for username
- [ ] make register also require to set a username, not like current one which take the user's name in email
- [ ] for any design change should follow what in DESIGN.txt
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.10 account auto delete
- [ ] add account auto delete for not active for 1 months, and said this in register page
- [ ] See what it TODO.md todo 8 and after, letting admin dashboard to change this not active periods
- [ ] Can create a white list which will not be delete overall, this is also should be possible to edit in admin dashboard
- [ ] also protect default demo users (in todo 6.2) from automatic deletion (like will add it automatically); system announcements are durable records rather than users and therefore are outside account cleanup (see 6.11)
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.11 Add a production system-announcement channel
- [x] Replace the fake Announcement friend/DM with a dedicated Updates page in the primary navigation
- [x] Keep announcements separate from users, profiles, friendships, presence, Time Bank, and direct-message conversations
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

#### 6.14 for users profile page that is not friends create a add friends button  
- [ ] for users profile page that is not friends create a add friends button  
- [ ] for the user profile that is already friends, that same button should be change to remove friends button

#### 6.15 Forgot password feature
- [ ] add forgot password page in login
- [ ] (but we don't have email system....)

#### 7.0 Deploy Plan
- [ ] for: Terraform + Free Cloud Provider + Python (for generate variable and verify)
- [ ] use Python + boto3 for monitor and devops (check EC2, CloudWatch, auto reboot services), health check and warning
- [ ] CI/CD: GitHub Actions

#### 8. Admin and operations control plan
- [ ] Use a hybrid administration model: keep product/user operations in a private web dashboard, while infrastructure, secrets, database credentials, TLS, backups, and deployment settings remain outside the application in environment variables and reviewed deployment configuration
- [ ] For the initial Docker deployment, use one host rather than requiring a second server: run the public app, PostgreSQL, and a separate admin service/container on a private Docker network
- [ ] Expose only the public app through the public reverse proxy; bind the admin service to localhost or a private network and use an SSH tunnel for the locally testable/default access path
- [ ] Do not rely on an unlinked or hard-to-guess `/admin` URL for protection, and do not publish the admin port directly to the internet
- [ ] Reuse the Go domain/store layer where practical, but give the admin service a separate entry point, route table, authentication policy, and narrowly scoped database access so public-route mistakes cannot expose admin handlers

##### 8.1 Admin identity and authorization
- [ ] Create admin identities out of band; never allow public admin registration or promotion from ordinary account settings
- [ ] Add explicit admin roles/permissions (for example support read-only, moderator, and owner) and deny every admin action by default unless the role permits it
- [ ] Require a separate short-lived admin session, secure HTTP-only cookies, CSRF protection, login rate limits, and password re-authentication for destructive actions; keep this flow fully testable without an external identity service
- [ ] Record an append-only audit event for every admin login and action, including actor, action, target, time, result, request/correlation ID, and a reason; never store passwords, tokens, or message contents unnecessarily in the audit record

##### 8.2 Dashboard scope
- [ ] Add read-only operational summaries first: user count, active/inactive account count, total completed work/play time, message counts, and recent job failures; use aggregate queries and pagination rather than loading all users
- [ ] Add user lookup and account status controls; prefer suspend/restore and a deletion grace period over immediate permanent deletion
- [ ] Make permanent deletion an explicit, re-authenticated action with a typed confirmation, recorded reason, preview of affected data, and asynchronous cleanup that keeps related rows and uploaded objects consistent
- [x] Add durable system announcements stored in PostgreSQL with draft, scheduled/published, expired, and cancelled states; the public Updates feed periodically reloads authoritative data and any future SSE event must only invalidate that data
- [x] For the initial all-users audience, enforce the 2,000-character content limit, render text without HTML insertion, show an escaped preview, and require typed confirmation before immediate publication
- [ ] Add scoped announcement audiences only with an explicit authorization and targeting design; keep `all` as the only supported audience until then

##### 8.3 Runtime policy versus deployment configuration
- [ ] Treat account inactivity/auto-delete as a product policy that may be managed in the dashboard, but validate safe bounds, audit every change, and show the number of accounts currently affected before activation
- [ ] Implement inactivity cleanup as a scheduled, idempotent background job with warning and grace periods, dry-run/report mode, retry tracking, and protection for admins, legal holds, and recently active sessions
- [ ] Keep security- and infrastructure-critical settings outside the dashboard, including JWT/session secrets, database URL, admin network exposure, TLS, backup retention, cloud credentials, and Docker resource/network configuration; changing these requires a reviewed deployment
- [ ] Document which settings are live-reloaded and which require restart; do not store secrets in the general application-settings table

##### 8.4 Docker and production rollout
- [ ] Add a production Compose example with no public PostgreSQL port, separate least-privilege database users where practical, internal-only admin networking, health checks, persistent volumes, and a reverse proxy exposing only the public service
- [ ] Keep the admin service deployable on a second host later for stronger isolation, but do not require a second machine for the first small production deployment
- [ ] Back up and test restore before enabling destructive admin actions or automatic deletion; record failed admin jobs and repeated admin login failures in local logs and the dashboard
- [ ] Add handler/store tests for authorization, CSRF, validation, audit creation, aggregate queries, system-message lifecycle, deletion safety, and failure/retry behavior
- [x] Write a focused document in `doc/` covering the trust boundary, Docker topology, access procedure, role permissions, auditable actions, recovery, and incident response (`doc/admin_operations.md`)

##### 8.5 Admin dashboard frontend
- [x] Add the initial admin frontend, navigation, authentication screen, and narrowly scoped API only after establishing the separate service, role checks, sessions, CSRF protection, and audit records
- [x] Keep the dashboard frontend with the private admin service and out of the public Time Bank route table, sidebar, account menu, and static-file server; opening the public site must not reveal or provide a link to it
- [x] Keep the admin frontend in this repository, but separate it from the public frontend with this layout: existing public files remain in `web/pages/` and `web/static/`; admin HTML goes in `web/admin/pages/`; admin CSS and JavaScript go in `web/admin/static/css/` and `web/admin/static/js/`
- [x] Continue using vanilla HTML, CSS, and JavaScript with no frontend build step; a separate frontend repository is not needed unless the dashboard later has an independent team, release cycle, or technology stack
- [x] Add `cmd/admin/main.go` as the private admin service entry point with its own handler/router and static-file allowlist; keep `cmd/server/main.go` as the public Time Bank service and never register admin pages, APIs, or static paths in its route table
- [x] Serve admin browser assets through a distinct path such as `/admin-static/`, not the public `/static/` path, and keep the admin login/session JavaScript separate from `web/static/js/account-nav.js`
- [x] Add serving-boundary tests proving that the public service returns not found for `/admin`, every admin page, `/admin-static/`, and files below `web/admin/`, while the private admin service serves only explicitly allowed admin files
- [x] Build separate public and admin runtime images/targets from the same repository for production: the public image should copy only public web assets, and the admin image should contain the admin binary/assets; run both containers on the same host/private Docker network without exposing the admin container publicly
- [ ] Share only presentation primitives that contain no authentication or privileged behavior; if common CSS tokens/components are extracted later, package or copy them deliberately so neither service must expose the other service's static directory
- [x] Follow `doc/DESIGN.txt` and reuse the existing visual language where practical: near-black canvas, regular-weight type, mono uppercase labels, hairline cards/tables, pill controls, clear focus states, and responsive layouts
- [x] Create a dedicated admin shell with the signed-in administrator and role always visible, a session-expiry warning, logout, and navigation for Overview, Users, Announcements, Policies, Jobs, and Audit log
- [x] Render navigation and controls according to the administrator's permissions for clarity, while still requiring the server to authorize every page load and API action; hidden or disabled buttons are not an authorization boundary
- [x] the design should follow what in DESIGN.txt

###### 8.5.1 Sign-in and shared browser behavior
- [x] Add a separate password-based admin sign-in flow that works locally; do not reuse an ordinary Time Bank user session as an admin session and do not store admin tokens in `localStorage`
- [x] Use secure HTTP-only admin cookies, same-origin requests, and the server-provided CSRF mechanism for every state-changing request
- [ ] Handle loading, empty, success, validation, forbidden, expired-session, network-error, and retry states consistently; redirect to admin sign-in on an expired session without losing an unsaved form without warning
- [ ] Add an accessible confirmation dialog component that traps focus, closes safely with Escape, restores focus to its trigger, and clearly identifies the exact target and effect
- [ ] Escape user and announcement content when rendering, avoid unsafe HTML insertion, and keep the admin Content Security Policy narrow

###### 8.5.2 Overview
- [ ] Add summary cards for total users, active/inactive users, completed work/play/total time, system announcements, and failed jobs; label completed-time totals so they are not confused with currently running timers
- [ ] Show when dashboard data was last refreshed, provide manual refresh, and avoid second-by-second polling; later use a private event stream only for invalidation followed by an authoritative reload
- [ ] Make every summary useful without a chart first; add small accessible charts only where they clarify a trend and always provide the same values as text

###### 8.5.3 Users and account actions
- [ ] Add a paginated user table with server-side search, status filters, and columns for username, email, created time, last activity, account status, and completed Time Bank totals
- [ ] Add a user detail page or side panel showing account state, relevant profile/settings, activity summary, deletion/whitelist state, and recent admin actions without exposing password hashes, tokens, or unnecessary private-message content
- [ ] Add suspend and restore controls that require a reason, show a review step, prevent duplicate submission, and display the authoritative server result
- [ ] Add a deletion flow that first loads an impact preview, then requires the administrator's re-authentication, reason, and typed target username; show the grace-period deadline and job status, and allow cancellation when policy permits
- [ ] Never remove a user row optimistically after a destructive request; show pending, completed, cancelled, or failed status returned by the server

###### 8.5.4 Announcements
- [ ] Add an announcement list with status and audience filters plus clear draft, scheduled, published, expired, and cancelled labels
- [ ] Add an editor for message content, audience, publish time, and expiry time with validation, character limits, saved-draft state, and an accurate escaped preview matching the user-facing Updates display
- [ ] Require a final confirmation for publish-to-all, show the affected audience estimate, and prevent editing a published record in ways that would hide its audit history; use a new revision when necessary
- [ ] Show delivery/publish status without claiming every user has read the message unless the backend provides authoritative receipt data

###### 8.5.5 Policies, whitelist, jobs, and audit log
- [ ] Add an inactive-account policy form for warning, grace, and deletion periods, showing the current saved policy, safe allowed range, whether it is active, and whether a restart is required
- [ ] Add a searchable auto-delete whitelist with add/remove reason and confirmation; clearly mark protected demo/system/admin identities and prevent controls the current role cannot use
- [ ] Before saving a policy change, run and display the backend impact preview/dry run, including affected account count and next execution time, then require re-authentication for enabling deletion or making it more aggressive
- [ ] Add a jobs page showing job type, state, progress, created/started/finished times, retry count, and safe error summary, with permission-controlled retry or cancel actions
- [ ] Add a read-only, paginated audit table filterable by administrator, action, target, result, request ID, and time range; provide a detail view but no browser control to edit or delete audit records

###### 8.5.6 Frontend verification
- [ ] Test admin page/static-file serving separately and verify that the public server cannot serve admin pages or assets
- [ ] Add browser-JavaScript tests for permission-based rendering, pagination/filter state, output escaping, CSRF submission, expired sessions, confirmation dialogs, duplicate-submit prevention, and non-optimistic destructive actions
- [ ] Manually verify keyboard-only use, screen-reader labels/status announcements, focus behavior, narrow mobile layout, large tables, slow requests, failed requests, and all read-only/disabled permission states
- [ ] Keep a separate admin frontend cache version and update it when admin assets change; do not couple it to the public `frontendVersion` unless both asset sets changed

##### 8.6 Optional external production integrations
- [ ] After the complete admin system works and is tested locally, optionally evaluate hosted MFA/SSO, a managed VPN, a cloud secret manager, and external alert delivery as one production-hardening task; these integrations must not block local development or be required by the initial admin implementation

#### 9 Add a installable Time bank program (Time Bank Tracker) (Window)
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
- [ ] This is a tab in installable time bank program
- [ ] 

#### 9.2 On top Timer
- [ ] for the time bank program, it will contains a feature that can turn on or off, default will turn on
- [ ] that this will create a always on top timer that shows activity time, and has 3 button under that timer
- [ ] one button shows icons of start working, and another is start palying
- [ ] and middle should have a stop buttons
- [ ] also in the setting, user should be possible to set the shortcut key for working and playing (no need for stop, for play timer running, hit start play timer means stop, and when timer is still in that play timer counting and stop state hit paly timer will restart, but in stop play state hit work will start work timer. for work timer just opposite)
- [ ] for this timer has 2 color, for playing time it is red, for working time it is blue-ish color
- [ ] Design should follow what in DESIGN.txt
- [ ] and for mouse hover without pressing ctrl, it will became Transparent (how Transparent can also be do in settings)
- [ ] when mouse hover it with ctrl it will be clickable, and if user drag it can move where timer is
- [ ] for open and close should store where user set potition is in user's local
- [ ] 

#### 10 Add new big feature "Program"
- [ ] which make the timer that only use web timer as default time
- [ ] The tracking of specific program's time will separately display in this tab (for example: Krita total time 124 hr, Minecraft total time -521 hr....)
- [ ] 

#### New system: level system
- [ ] This will lock DM or many other feature that people might create account just make the environments terrible
- [ ] Let admin dashboard can set the exp requirements to unlock add friends, DM feature
- [ ] level will growth with exp, and exp just total seconds (no matter is playing or working time)
- [ ] 

#### 20 Export feature
- [ ] add export the current user's Time relate data (play work time, and charts)
- [ ] This is in settings page
- [ ] This is only for export time to local, in case some user want to switch to local or web end of services
- [ ] 

#### 21 Local only version of Time bank
- [ ] create a local only version that should backend is a go program that can run in single execution files (not matter linux, mac, windows)
- [ ] only left home page, setting (the setting that will needed), charts
- [ ] 
