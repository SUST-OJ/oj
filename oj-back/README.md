# SUST OJ — Backend

Go backend for the SUST Online Judge platform. Built with [Gin](https://github.com/gin-gonic/gin), PostgreSQL, S3-compatible object storage, and OpenTelemetry.

---

## Requirements

| Tool | Version | Install |
|---|---|---|
| Go | ≥ 1.26 | [go.dev](https://go.dev/dl/) |
| Docker + Docker Compose | latest | [docker.com](https://www.docker.com/) |

---

## Quick Start

### 1. Clone and configure

```sh
git clone --recurse-submodules https://github.com/SUST-OJ/oj.git
cd oj/oj-back

cp .env.example .env
# Edit .env if needed — defaults work out of the box for local dev
```

### 2. Start infrastructure services

Starts **PostgreSQL**, **Redis**, **RabbitMQ**, **RustFS (S3)**, **Mailpit (SMTP)**, **OpenTelemetry Collector**, and **Jaeger** in Docker, along with a live-reloading containerized backend:

```sh
make docker-dev-up
```

To run the backend natively instead, stop the container so port 3437 is free:

```sh
docker stop sustoj-backend-dev
```

### 3. Run database migrations

```sh
make goose-up
```

### 4. Start the backend

```sh
make run
```

The API is now live at **http://localhost:3437**

---

## Make Targets

| Command | Description |
|---|---|
| `make run` | Run the backend directly with `go run` |
| `make build` | Compile binary to `tmp/main` |
| `make test` | Run all unit and integration tests |
| `make lint` | Format (`go fmt`) and vet (`go vet`) all packages |
| `make docker-dev-up` | Start all Docker infrastructure services (detached) |
| `make docker-dev-down` | Stop all containers and **delete volumes** |
| `make docker-dev-logs` | Tail logs from all Docker containers |
| `make goose-up` | Apply all pending database migrations |
| `make goose-down` | Roll back the last database migration |
| `make goose-create name=<name>` | Create a new migration file |
| `make gen-swag` | Regenerate Swagger docs from source annotations |

---

## Service Dashboards & URLs

| Service | URL | Credentials |
|---|---|---|
| **API** | http://localhost:3437 | — |
| **Scalar API Reference** ⚠️ dev only | http://localhost:3437/scalar | — |
| **Swagger UI** ⚠️ dev only | http://localhost:3437/swagger/index.html | — |
| **Swagger JSON** ⚠️ dev only | http://localhost:3437/swagger/doc.json | — |
| **Mailpit** (email inbox) | http://localhost:8025 | — |
| **RustFS Console** (S3) | http://localhost:9001 | `rustfsadmin` / `rustfsadmin` |
| **Jaeger** (distributed tracing) | http://localhost:16686 | — |
| **PostgreSQL** | `localhost:5432` | user: `sustoj` / pass: `secret` / db: `sustoj` |
| **SMTP** (Mailpit server) | `localhost:1025` | — |
| **OTel Collector gRPC** | `localhost:4317` | — |
| **OTel Collector HTTP** | `localhost:4318` | — |

> [!TIP]
> All outbound emails sent during local development are captured by **Mailpit** — nothing reaches a real inbox. Open http://localhost:8025 to read them.

---

## Environment Variables

Copy `.env.example` to `.env` and adjust as needed. All defaults are wired for the Docker dev stack.

```sh
# Service
SERVICE_NAME=sustoj-backend
PORT=3437
APP_ENV=development          # development | staging | production

# Database
DB_DSN=postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable

# S3 / Object Storage (RustFS locally, any S3-compatible in production)
S3_ENDPOINT=http://localhost:9000
S3_REGION=us-east-1
S3_ACCESS_KEY=rustfsadmin
S3_SECRET_KEY=rustfsadmin
S3_BUCKET_NAME=sustoj-verifications

# SMTP (Mailpit locally — no credentials needed)
SMTP_HOST=localhost
SMTP_PORT=1025
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_SENDER=noreply@sustoj.org

# OpenTelemetry
OTEL_COLLECTOR_ADDR=localhost:4317
OTEL_COLLECTOR_INSECURE=true   # set false in production (uses TLS)

# Judge server authentication
JUDGE_SERVER_SECRET=judgesecret
```

> [!IMPORTANT]
> Never commit `.env`. It is already listed in `.gitignore`.

---

## Migrations

Migrations are managed with [Goose](https://github.com/pressly/goose) and live in the `migrations/` directory.

```sh
# Apply all pending migrations
make goose-up

# Roll back the last migration
make goose-down

# Create a new migration file
make goose-create name=add_contest_table
```

---

## API Documentation

Swagger annotations are embedded in the source code. After any route or model changes, regenerate the docs:

```sh
make gen-swag
```

Docs are written to `docs/`. Both UIs are **only registered when `APP_ENV=development`** — they return 404 in staging and production.

- **Scalar** (recommended) → http://localhost:3437/scalar
- **Swagger UI** → http://localhost:3437/swagger/index.html

> [!WARNING]
> Never set `APP_ENV=development` in a production or public-facing environment — doing so exposes the full API schema.

---

## Running Tests

```sh
make test
```

Tests use a separate database connection. Make sure `make docker-dev-up` and `make goose-up` have been run first so the schema is in place.

---

## Project Structure

```
.
├── config.go                   # Env config loading
├── main.go                     # Entry point, service wiring
├── tracing.go                  # OpenTelemetry setup
├── controllers/v1/             # Route handlers grouped by domain
│   ├── auth/                   # Signup, signin, OTP, password reset
│   ├── judge/                  # Judge server endpoints (secret-auth'd)
│   ├── problems/               # Problem CRUD, testcases, collaborators
│   ├── submissions/            # Submission CRUD
│   └── users/                  # User profile, admin CRUD, verification
├── middlewares/v1/             # RequireAuth, RequireRoles, OptionalAuth, JudgeServer
├── models/v1/                  # DB struct definitions
├── routers/v1/                 # Route registration
├── services/                   # S3, Email (SMTP/console), Sessions
├── migrations/                 # Goose SQL migration files
└── docs/                       # Auto-generated Swagger docs
```
