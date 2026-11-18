# Architecture

SUST OJ is made of four services plus managed infrastructure. Each service lives in its own top-level directory and has its own Dockerfile.

![System diagram](../system-diagram-simple.jpg)

## Components

### Frontend: `oj-front`

A SvelteKit 3 app (Svelte 5 runes, Tailwind CSS 4) served by `@sveltejs/adapter-node`.

- Talks to the backend with a typed client (`openapi-fetch`) generated from the backend's Swagger spec. See [Regenerating API types](development.md#regenerating-api-types).
- Uses Monaco for the code editor and highlight.js for rendering submitted code.
- Renders problem statements with `marked`, sanitizes the HTML with DOMPurify, and renders math with KaTeX. `marked` and KaTeX load from jsDelivr at pinned versions with Subresource Integrity hashes.
- Reads `PUBLIC_API_URL` at runtime (declared in `src/env.ts`), so one image works in every environment.

### Backend API: `oj-back`

A Go service built on Gin that exposes a versioned REST API under `/v1`.

| Area | Routes | Notes |
|---|---|---|
| Auth | `/v1/auth/*` | Sign-up with email OTP, sign-in, sign-out, password reset, student-email verification. Rate limited per IP. |
| Problems | `/v1/problems/*` | CRUD, samples, collaborators, lead setter, bulk testcase upload (ZIP), testcase ordering, custom checkers. |
| Submissions | `/v1/submissions/*` | Create, list and view submissions and per-testcase results. Rate limited. |
| Users | `/v1/users/*` | Profiles, search, session management, email change, manual (ID card) verification, admin CRUD. |
| Judge | `/v1/judge/*` | Internal endpoints for judge workers. Authenticated with the `X-Judge-Server-Secret` header. |

Backing services:

- **PostgreSQL** stores all relational data in the `sustoj` schema. Migrations live in `oj-back/migrations` and are applied with [Goose](https://github.com/pressly/goose).
- **S3-compatible object storage** stores testcase input/output files and uploaded ID cards. RustFS is used locally; any S3-compatible service works in production.
- **Redis (Valkey in production)** backs the token-bucket rate limiter.
- **RabbitMQ** carries submission IDs to judge workers on the durable `submissions` queue.
- **SMTP** sends OTP and notification emails. Mailpit captures them locally.
- **OpenTelemetry** traces and logs are exported over OTLP/gRPC.

Sessions are opaque bearer tokens. Only a SHA-256 hash of each token is stored in the `Sessions` table, so a database leak doesn't expose usable tokens.

### Judge: `oj-judge`

A Rust worker that consumes the `submissions` queue, compiles and runs code inside `ssandbox`, and reports results back to the backend. Each worker runs `available_parallelism - 1` submissions concurrently (at least one). See [judge.md](judge.md).

### Sandbox: `ssandbox`

A Rust library and CLI, included as a git submodule, that runs an untrusted process with:

- new mount, PID, network, IPC and UTS namespaces, and `pivot_root` into a temporary root filesystem
- cgroups v2 limits for memory, CPU and PID count
- a watchdog that kills the process when it exceeds the time limit
- `rlimit` limits on output file size, with core dumps disabled
- a seccomp syscall allow-list on x86_64

## Data model

```mermaid
erDiagram
    Users ||--o{ Submissions : writes
    Users ||--o{ ProblemSetters : "is setter on"
    Problems ||--o{ ProblemSetters : "has setters"
    Problems ||--o{ Testcases : has
    Problems ||--o{ Submissions : receives
    Problems }o--o| Checker : "judged by"
    Submissions ||--o{ SubmissionTestcase : "has results"
    Testcases ||--o{ SubmissionTestcase : "evaluated in"
    Users ||--o{ Sessions : has
```

| Enum | Values |
|---|---|
| `user_type` | `student`, `problem_setter`, `admin` |
| `prog_language` | `c`, `cpp`, `java`, `python`, `go`, `rust` |
| `prob_status` | `draft`, `pending`, `published` |
| `verdict_type` | `PENDING`, `AC`, `WA`, `TLE`, `MLE`, `RE`, `CE`, `SE`, `SK` |

Testcase metadata (label, serial, sample flag) is stored in Postgres; the input and output files themselves are stored in object storage.

## Roles

| Role | Can |
|---|---|
| Visitor | Browse published problems, profiles and submissions. |
| Student | Everything a visitor can, plus submit solutions and manage their own account and sessions. Verifying a student email or ID card marks the account as verified. |
| Problem setter | Create problems, manage testcases and checkers on problems they collaborate on, add collaborators, and list users. |
| Admin | Everything, plus user management, role changes and reviewing manual verifications. |

## Submission lifecycle

```mermaid
sequenceDiagram
    autonumber
    participant U as User
    participant B as oj-back
    participant DB as PostgreSQL
    participant Q as RabbitMQ
    participant J as oj-judge
    participant S as ssandbox

    U->>B: POST /v1/submissions
    B->>DB: insert submission (verdict PENDING)
    B->>Q: publish {problem_id, submission_id}
    B-->>U: 201 Created
    Q->>J: deliver message
    J->>B: GET /v1/submissions/:id
    J->>B: GET /v1/judge/problems/:id, /testcases, /checker
    J->>S: compile (CE on failure)
    loop each testcase, in serial order
        J->>B: GET testcase input/output files
        J->>S: run with time and memory limits
        J->>J: compare output (default or custom checker)
        J->>B: POST /v1/judge/submissions/:id/testcases
    end
    Note over J: after the first non-AC testcase,<br/>the remaining ones are reported as SK
    J->>B: PUT /v1/judge/submissions/:id/status
    J->>Q: ack
    U->>B: GET /v1/submissions/:id (polling)
```

The final verdict is the verdict of the first failing testcase, or `AC` if all pass. Infrastructure failures in the judge are reported as `SE` (system error).

## Observability

Both the backend and the judge read `OTEL_COLLECTOR_ADDR` and export traces over OTLP/gRPC. The judge creates a span per submission tagged with `submission_id` and `problem_id`. Locally, the collector forwards traces to Jaeger at http://localhost:16686.
