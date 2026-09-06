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

### 3.5 Suggested order to work

1. Database connection  
2. Users table  
3. Password hashing  
4. Register endpoint  
5. Login endpoint  
6. Auth middleware + `/me`  
7. Tests + polish


### 4. Real-world readiness
- [ ] Add proper **error responses** (JSON error messages instead of plain text)
- [ ] Decide how you want to return data (plain text → JSON is the next step)
- [ ] Write a few more tests (happy path + error path)
- [x] Add a `Makefile` or simple scripts (`make run`, `make test`)

### 5. Deployment (when you want to put it online)
- [x] Create a `Dockerfile`
- [x] Learn how to run it with Docker
- [ ] Later: deploy to a free/cheap platform (Railway, Fly.io, Render, VPS…)

### 6. More
- [ ] let home page and charts page be usable even if without register and login just work as guest (but the data should not save in database, but where?)
- [ ] build a profile page which shows: username, created at, do how many time bank session, play time total, work time total, time total (in day, week, month), and also show charts here
- [ ] add the friends page which can show real time progress of friends, and by click friends can shows their profile
- [ ] create a default demo friend for all user that have some fake data (in database level) (but in frontend should mark it as demo)
- [ ] have friend delete feature (even for demo friends)
- [ ] for the friends feature is kind of request that, it is sending requirements to became friends, which should be accept to became friends
- [ ] add setting pages, that can: change pw, change username, change email, set on or off for allow to add friends
- [ ] add explore page, this is where to searching friends, but before user typing anythings, it will automatically recommends some user to add
- [ ] have leader board page, that have 3 sub tab of: work time, play time, total time

---

### Suggested order for you right now

1. Environment variable for the port  
2. Graceful shutdown  
3. Better logging (`log/slog`)  
4. Health endpoint + simple middleware  
5. Dockerfile  

Would you like me to show you the code for the next step (for example graceful shutdown + port from environment variable)? Just say which number you want to do first.
