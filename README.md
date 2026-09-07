# Go Server Template

A lightweight, production-ready Go HTTP web server template built with the Go standard library 

---

## 🚀 Quick Start

### Prerequisites

- [Go](https://go.dev/dl/) `1.24+` installed
- *(Optional)* [Docker](https://www.docker.com/) & [Docker Compose](https://docs.docker.com/compose/)

### 1. Clone & Run Locally

```bash
# Clone the repository
git clone https://github.com/tbkmax/go_server_template.git
cd go_server_template

# Create .env file if not exist
make setup

# Run the server directly
make run
```

Or using standard Go toolchain:

```bash
go run ./cmd/server
```

The server will start at **`http://localhost:8080`**.

### Frontend layout

The browser UI follows a small production-oriented structure without requiring a frontend framework:

```text
web/
├── pages/          # Server-rendered HTML page bodies
└── static/
    ├── css/        # Shared and page-specific styles
    └── js/         # Shared and page-specific browser code
```

Application navigation is injected by the Go server from one shared definition. Only `/static/` is publicly exposed; source pages and design documentation are not served directly.

### 2. Run Tests

```bash
make test
# or: go test -v ./...
```

### 3. Build & Run Binary

```bash
# Compile binary to bin/server
make build

# Execute binary
make exe
```

---

## 🌐 Endpoints

| Method | Endpoint | Description | Sample Response |
| :--- | :--- | :--- | :--- |
| `GET` | `/` | TimeBank static dashboard | `index.html` |
| `GET` | `/charts` | TimeBank charts view | `charts.html` |
| `GET` | `/health` | Health check endpoint | `OK` (Status 200) |
| `GET` | `/hello` | Greeting demo endpoint | `Hello, World!` (Status 200) |

---

## ⚙️ Configuration

The application is configured using environment variables. All variables include production-ready defaults:

| Variable | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `PORT` | `string` | `8080` | Port the HTTP server listens on |
| `HOST` | `string` | `""` *(all interfaces)* | Host IP address to bind to |
| `READ_TIMEOUT` | `duration` | `10s` | Maximum duration for reading request |
| `WRITE_TIMEOUT` | `duration` | `10s` | Maximum duration for writing response |
| `IDLE_TIMEOUT` | `duration` | `120s` | Maximum time to wait for next request on keep-alive |
| `SHUTDOWN_TIMEOUT` | `duration` | `10s` | Grace period for completing active requests on exit |

### Example: Running with Custom Environment

```bash
PORT=3000 READ_TIMEOUT=5s go run ./cmd/server
```

---

## 🐳 Docker & Containerization

### Build & Run with Docker

```bash
# Build the Docker image
docker build -t go-server-template .

# Run container on port 8080
docker run -p 8080:8080 go-server-template
```

### Run with Docker Compose (includes PostgreSQL)

```bash
# Start server and PostgreSQL in background
docker compose up -d

# View application logs
docker compose logs -f app

# Stop containers
docker compose down
```

---

## 🛠️ Makefile Commands

| Command | Action |
| :--- | :--- |
| `make run` | Runs the server locally with `go run` |
| `make test` | Executes all unit tests across all packages |
| `make build` | Builds an optimized binary to `bin/server` |
| `make exe` | Executes the built binary in `bin/server` |
| `make setup` | Copies `.env.example` to `.env` if not present |

---

## 📄 License

This project is open source and available under the [MIT License](LICENSE).
