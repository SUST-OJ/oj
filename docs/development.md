# Development guide

This guide covers running SUST OJ locally, configuring each service, and the day-to-day tasks: tests, migrations, seeding and API type generation.

## Prerequisites

| Tool | Version | Needed for |
|---|---|---|
| Docker + Compose v2 | recent | Everything (infrastructure and the judge) |
| Go | 1.26+ | Backend outside Docker |
| Node.js | 22.17+ | Frontend outside Docker |
| pnpm | 10+ | Frontend outside Docker |
| Rust | stable | Judge and sandbox outside Docker |

Clone with submodules so `ssandbox/` is populated:

```bash
git clone --recurse-submodules https://github.com/SUST-OJ/oj.git
```

If you already cloned without them:

```bash
git submodule update --init --recursive
```

## Option A: the whole stack in Docker

From the repository root:

```bash
docker compose -f dev.compose.yml up --build
```

This starts every service defined in `oj-back/dev.compose.yml`, `oj-front/dev.compose.yml` and `oj-judge/dev.compose.yml`:

| Container | Purpose | Port(s) |
|---|---|---|
| `sustoj-frontend-dev` | Vite dev server with hot reload | 5173 |
| `sustoj-backend-dev` | Backend with [air](https://github.com/air-verse/air) live reload; runs migrations on start | 3437 |
| `sustoj-judge-dev` | Judge worker (privileged, needs cgroups v2) | none |
| `db` | PostgreSQL 16 | 5432 |
| `redis` | Redis 7 | 6379 |
| `rabbitmq` | RabbitMQ with the management UI | 5672, 15672 |
| `s3` | RustFS (S3-compatible) | 9000, 9001 |
| `mailpit` | SMTP sink and web inbox | 1025, 8025 |
| `otel-collector`, `jaeger` | Tracing | 4317, 4318, 16686 |

Seed sample users and problems:

```bash
docker exec sustoj-backend-dev go run cmd/seed/main.go
```

The source directories are mounted into the frontend and backend containers, so edits on the host reload automatically. The judge is built into its image, so rebuild it after judge or sandbox changes:

```bash
docker compose -f dev.compose.yml up --build judge
```

## Option B: run a service natively

Start the infrastructure in Docker, then run the service you're working on from your host.

### Backend

```bash
cd oj-back
cp .env.example .env      # adjust if needed; never commit .env
make docker-dev-up        # Postgres, Redis, RabbitMQ, RustFS, Mailpit, OTel, Jaeger (+ the dockerized backend)
docker stop sustoj-backend-dev   # free port 3437 for the native backend
make goose-up
make run
```

See [oj-back/README.md](../oj-back/README.md) for all `make` targets.

### Frontend

```bash
cd oj-front
pnpm install
pnpm dev                  # http://localhost:5173
```

The frontend calls the API at `PUBLIC_API_URL`, which defaults to `http://localhost:3437`.

### Judge

The judge and sandbox use Linux-only features (namespaces, cgroups v2, `pivot_root`, seccomp) and must run as root, so in practice you run them in Docker. On macOS, `oj-judge/.cargo/config.toml` targets `x86_64-unknown-linux-gnu`, which lets `cargo check` and rust-analyzer work, but you can't link or run the binary natively.

```bash
cd oj-judge
cargo check
```

## Environment variables

### Backend (`oj-back`)

| Variable | Default | Description |
|---|---|---|
| `SERVICE_NAME` | `sustoj-backend` | Service name reported to OpenTelemetry |
| `PORT` | `3437` | HTTP port |
| `APP_ENV` | `development` | `development`, `staging` or `production`. Swagger and Scalar are only served in `development`. |
| `DB_DSN` | `postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable` | PostgreSQL connection string |
| `REDIS_ADDR` | `localhost:6379` | Redis address, used for rate limiting |
| `RABBITMQ_URL` | `amqp://guest:guest@localhost:5672/` | RabbitMQ connection URL |
| `S3_ENDPOINT` | none | S3-compatible endpoint URL |
| `S3_REGION` | none | S3 region |
| `S3_ACCESS_KEY` / `S3_SECRET_KEY` | none | S3 credentials |
| `S3_BUCKET_NAME` | `sustoj-verifications` | Bucket for testcases and ID card uploads |
| `MAX_TESTCASE_FILE_SIZE` | `10485760` | Maximum size of one testcase file, in bytes |
| `SMTP_HOST` / `SMTP_PORT` | `localhost` / `1025` | SMTP server |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | empty | SMTP credentials (not needed for Mailpit) |
| `SMTP_SENDER` | `noreply@sustoj.org` | From address on outgoing mail |
| `JUDGE_SERVER_SECRET` | none | Shared secret judge workers send in `X-Judge-Server-Secret`. Required when `APP_ENV` isn't `development`; the backend refuses to start without it. |
| `FRONTEND_URL` | `http://localhost:5173` | Origin allowed by CORS |
| `TRUSTED_PROXIES` | none | Comma-separated proxy IPs or CIDRs whose `X-Forwarded-For` is trusted |
| `OTEL_COLLECTOR_ADDR` | `localhost:4317` | OTLP/gRPC collector address |
| `OTEL_COLLECTOR_INSECURE` | `false` | Set to `true` when the collector doesn't use TLS |

### Frontend (`oj-front`)

| Variable | Default | Description |
|---|---|---|
| `PUBLIC_API_URL` | `http://localhost:3437` | Base URL of the backend API. Read at runtime and exposed to the browser. |
| `PORT` | `3000` | Port for the production Node server (`node build`) |

`@sveltejs/adapter-node` also supports `ORIGIN`, `HOST` and the proxy header variables described in its [documentation](https://svelte.dev/docs/kit/adapter-node#Environment-variables).

### Judge (`oj-judge`)

| Variable | Default | Description |
|---|---|---|
| `BACKEND_URL` | `http://app:3437` | Base URL of the backend |
| `JUDGE_SECRET` | `judgesecret` | Must equal the backend's `JUDGE_SERVER_SECRET`. Always set it outside local development. |
| `RABBITMQ_URL` | `amqp://guest:guest@rabbitmq:5672` | RabbitMQ connection URL |
| `CONTAINERS_DIR` | `./containers` | Directory containing the per-language `container.json` files |
| `OTEL_COLLECTOR_ADDR` | `http://localhost:4317` | OTLP/gRPC collector endpoint |
| `SERVICE_NAME` | `sustoj-judge` | Service name reported to OpenTelemetry |
| `RUST_LOG` | `info` | Log filter ([`EnvFilter`](https://docs.rs/tracing-subscriber/latest/tracing_subscriber/filter/struct.EnvFilter.html) syntax) |

## Database migrations

Migrations are plain SQL files in `oj-back/migrations`, managed with Goose:

```bash
cd oj-back
make goose-up                              # apply pending migrations
make goose-down                            # roll back the latest migration
make goose-create name=add_contest_table   # create a new migration file
```

Production images run `goose up` automatically before starting the server.

## Seed data

`make seed` (or `go run cmd/seed/main.go`) truncates the application tables and inserts sample users, problems, testcases and submissions. Every seeded user's password is `password123`. **Never run the seed against a database you care about.**

## Tests

```bash
cd oj-back
make test
```

The backend tests are integration tests: they need the Docker infrastructure running, apply migrations first, run packages serially, and re-seed the database when they finish.

For the frontend:

```bash
cd oj-front
pnpm check      # svelte-check + TypeScript
pnpm lint       # Prettier + ESLint
pnpm build      # production build
```

## Regenerating API types

The frontend's typed API client is generated from the backend's Swagger annotations. After changing a route or a request/response model:

```bash
cd oj-back
make gen-swag
```

```bash
cd oj-front
pnpm gen-api
```

`gen-swag` writes `oj-back/docs/` (git-ignored; the production image regenerates it at build time). `gen-api` converts `oj-back/docs/swagger.json` to OpenAPI 3 (`src/lib/api/openapi.json`) and generates `src/lib/api/schema.d.ts`. Commit both frontend files with your change.

## Useful local URLs

| Service | URL | Credentials |
|---|---|---|
| Web app | http://localhost:5173 | seeded users |
| API | http://localhost:3437 | none |
| Scalar API reference | http://localhost:3437/scalar | none |
| Swagger UI | http://localhost:3437/swagger/index.html | none |
| Mailpit | http://localhost:8025 | none |
| RabbitMQ management | http://localhost:15672 | `guest` / `guest` |
| RustFS console | http://localhost:9001 | `rustfsadmin` / `rustfsadmin` |
| Jaeger | http://localhost:16686 | none |
| PostgreSQL | `localhost:5432` | `sustoj` / `secret`, database `sustoj` |
