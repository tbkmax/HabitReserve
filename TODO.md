Here’s a practical **todo list** for turning your current basic server into a solid, runnable web server (beginner-friendly order):

### 1. Project basics (do these first)
- [x] Make sure you have a proper `go.mod` (`go mod init app` or your module name)
- [x] Put the port in a variable / environment variable instead of hard-coding `:8080`
- [x] Add a simple `README.md` that explains how to run the project

### 2. Make the server more robust
- [x] Add **graceful shutdown** (so the server stops cleanly when you press Ctrl+C)
- [x] Add **request timeouts** (`ReadTimeout`, `WriteTimeout`, `IdleTimeout`)
- [x] Replace `fmt.Println` + `log.Fatal` with better logging (at least `log/slog` which is built-in)

### 3. Better structure & features
- [x] Add a **health check** endpoint (`/health` → returns `OK`)
- [x] Add **middleware** (at least a simple request logger + panic recovery)
- [x] Move configuration into a small `config` package or use environment variables
- [x] Support serving **static files** (CSS, JS, images) if you need a frontend later

Here’s a clear **todo list** for the **Database + User / Register** part:

#### 3.5.1. Preparation
- [x] Choose database → **PostgreSQL**
- [x] Install PostgreSQL (Docker)
- [x] Create a database (in Docker Compose)
- [x] Add `DATABASE_URL` to your environment variables / `.env`

#### 3.5.2. Database connection
- [x] Add a database driver (`github.com/jackc/pgx/v5` or `database/sql` + `lib/pq`)
- [x] Create a `database` package (or `internal/database`)
- [x] Write a function to connect to the database
- [x] Test that the connection works
- [x] Make the connection close cleanly when the server shuts down

#### 3.5.3. Database schema
- [x] Create a `users` table (id, email, password_hash, created_at…) (see `doc/users_data_table.md`)
- [x] Write the SQL migration
- [x] Run the migration

#### 3.5.4. Password handling
- [x] Add `golang.org/x/crypto/bcrypt`
- [x] Write helper functions: `HashPassword()` and `CheckPassword()`

#### 3.5.5. User features (API)
- [x] `POST /register`
  - Receive email + password 2 times
  - Validate input  
  - Hash password  
  - Save user to database  
  - Return success or error
- [x] `POST /login`
  - Receive email + password  
  - Check user exists  
  - Compare password  
  - Return a token (start with JWT) or simple success
- [x] `GET /me` (protected route)
  - Only works if the user is logged in  
  - Returns current user info

#### 3.5.6. Authentication middleware
- [x] Create middleware that checks the token / session
- [x] Protect routes that need login (example: `/me`)

#### 3.5.7. Basic quality
- [x] Return proper JSON responses (success + error)
- [x] Add simple validation (email format, password length…)
- [x] Write tests for register and login
- [x] Handle common errors (email already exists, wrong password…)

---

### 3.6.1 Build the Time bank to be enough for publish
- [x] Let time data in same user stay same even user open it in multiple places (stay sync (consider about if it will affect the server performance if a lot of user, and choose best one))
- [x] if it is new register the local time will directly became the new user's time data, for login just remember to display the correct time data
- [x] add logout under the settings when click right top's icon with red color (or what color is mentioned in doc/timebank_design.txt)


### 4. Real-world readiness
- [x] Add proper **error responses** (JSON errors for API routes; normal web responses elsewhere)
- [x] Decide how you want to return data (JSON for `/api/*`, HTML/plain text for web routes)
- [x] Write a few more tests (happy path + error path)
- [x] Add a `Makefile` or simple scripts (`make run`, `make test`)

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
- [ ] Remove /hello and documentation relate to it
- [ ] create a DM system, that will based on user setting of visibility of private/public/friend_only to chat with other user
- [ ] this chat system should have feature that check user is read or not, and for not continuos conversation should have simple time stamp
- [ ] have real time typing indication like Discord
- [ ] This chat should not be a tab, should be a pop up screen when user open it
- [ ] user can start a chat in friend tab (add a button to start open DM screen)
- [ ] make sure page follows doc/DESIGN.txt
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.5
- [ ] create a forum tab 
- [ ] 

#### 6.6
- [ ] add change language in left of top right's user icon, now only English option
- [ ] 

#### 6.7
- [ ] add account delete feature, can be delete in setting page, but in delete process should re-enter the user name as a final verify