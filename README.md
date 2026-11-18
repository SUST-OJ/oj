<div align="center">

<img src="oj-front/src/lib/assets/logo.png" alt="SUST OJ logo" width="96" />

# SUST OJ

**An online judge for Shahjalal University of Science and Technology**

Write problems, submit solutions in six languages, and get verdicts from a sandboxed Rust judge.

[Architecture](docs/architecture.md) · [Development](docs/development.md) · [Judge & sandbox](docs/judge.md) · [Deployment](docs/deployment.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

</div>

---

<p align="center">
  <img src="oj-front/static/pages-ss/problem-statement.png" alt="Problem statement page" width="860" />
</p>

## Features

- **Problem authoring.** Problem setters draft problems with Markdown and LaTeX statements, notes and editorials, upload testcases in bulk, reorder them, invite collaborators, and optionally attach a custom checker (C/C++ or Python).
- **Six languages.** C, C++, Java, Python, Go and Rust. Each language's compile and run commands live in a small declarative `container.json`.
- **Sandboxed judging.** Submissions are compiled and run inside [`ssandbox`](https://github.com/mdgaziur/ssandbox), which uses Linux namespaces, `pivot_root`, cgroups v2 and seccomp to enforce time, memory, file-size and process limits.
- **Per-testcase verdicts.** `AC`, `WA`, `TLE`, `MLE`, `RE`, `CE`, `SE` and `SK` (skipped), with time and memory usage per testcase.
- **Student verification.** Users verify automatically through an OTP sent to their university email, or by uploading an ID card for an admin to review.
- **Admin dashboard.** Manage users, roles, problems, publication status and pending verifications.
- **Observability.** The backend and judge export OpenTelemetry traces; Jaeger is included for local development.

## Architecture

```mermaid
flowchart LR
    U[Browser] -->|HTTPS| F[oj-front<br/>SvelteKit]
    U -->|REST /v1| B[oj-back<br/>Go · Gin]
    F -->|SSR fetch| B
    B --> PG[(PostgreSQL)]
    B --> R[(Redis / Valkey<br/>sessions · rate limits)]
    B --> S3[(S3-compatible storage<br/>testcases · ID cards)]
    B -->|publish| Q[[RabbitMQ<br/>submissions queue]]
    Q -->|consume| J[oj-judge<br/>Rust]
    J -->|X-Judge-Server-Secret| B
    J --> SB[ssandbox<br/>namespaces · cgroups · seccomp]
    B -. OTLP .-> O[OpenTelemetry Collector]
    J -. OTLP .-> O
```

A submission is stored by the backend and its ID is published to RabbitMQ. A judge worker picks it up, downloads the source, testcases and checker over the authenticated `/v1/judge` API, compiles and runs everything inside the sandbox, and reports per-testcase results and the final verdict back to the backend. See [docs/architecture.md](docs/architecture.md) for the full lifecycle.

| Component | Path | Stack |
|---|---|---|
| Frontend | [`oj-front/`](oj-front) | SvelteKit 3, Svelte 5 (runes), Tailwind CSS 4, Monaco editor |
| Backend API | [`oj-back/`](oj-back) | Go, Gin, PostgreSQL (sqlx + Goose), Redis, RabbitMQ, S3, OpenTelemetry |
| Judge | [`oj-judge/`](oj-judge) | Rust, Tokio, lapin (AMQP), reqwest |
| Sandbox | [`ssandbox/`](https://github.com/mdgaziur/ssandbox) (git submodule) | Rust, Linux namespaces, cgroups v2, seccomp |
| Infrastructure | [`deploy/`](deploy) | Terraform (DigitalOcean), Kubernetes manifests, GitHub Actions |

## Quick start

You need **Docker** with Compose v2. The judge runs as a privileged container and needs **cgroups v2**, so it works on Linux and on Docker Desktop, but not on every rootless or restricted Docker setup.

```bash
git clone --recurse-submodules https://github.com/SUST-OJ/oj.git
cd oj
docker compose -f dev.compose.yml up --build
```

The backend container applies database migrations on startup and reloads on code changes. Once it's up, load the sample data:

```bash
docker exec sustoj-backend-dev go run cmd/seed/main.go
```

| Service | URL |
|---|---|
| Web app | http://localhost:5173 |
| API | http://localhost:3437 |
| API reference (Scalar, dev only) | http://localhost:3437/scalar |
| Mailpit (captures all outgoing email) | http://localhost:8025 |
| Jaeger (traces) | http://localhost:16686 |
| RabbitMQ management | http://localhost:15672 (`guest` / `guest`) |
| RustFS console (S3) | http://localhost:9001 (`rustfsadmin` / `rustfsadmin`) |

The seed creates these accounts, all with the password `password123`:

| Username | Role |
|---|---|
| `admin` | Admin |
| `setter1`, `setter2` | Problem setter |
| `student1` | Verified student |
| `student2` | Unverified student |

> [!WARNING]
> Every credential above is a local-development default. Don't reuse any of them in a deployed environment.

To work on one service with hot reload and native tooling instead, see [docs/development.md](docs/development.md).

## Repository layout

```
.
├── oj-front/          SvelteKit web app
├── oj-back/           Go REST API, migrations, seed data
├── oj-judge/          Rust judge worker
│   └── containers/    Per-language compile/run definitions (container.json)
├── ssandbox/          Sandbox library (git submodule)
├── deploy/
│   ├── terraform/     DigitalOcean infrastructure (DOKS, managed Postgres, VPC, firewall)
│   └── kubernetes/    Manifests for all services, ingress, HPA, cert-manager issuer
├── docs/              Project documentation
├── .github/           CI/CD workflow and Dependabot config
└── dev.compose.yml    Full local stack (includes each service's compose file)
```

## Documentation

| Document | What it covers |
|---|---|
| [Architecture](docs/architecture.md) | Components, data model, the submission lifecycle, roles and permissions |
| [Development](docs/development.md) | Running each service locally, every environment variable, tests, migrations, API type generation |
| [Judge & sandbox](docs/judge.md) | How judging works, adding a language, writing custom checkers |
| [Deployment](docs/deployment.md) | Provisioning with Terraform, Kubernetes manifests, the CI/CD pipeline |
| [Backend README](oj-back/README.md) | Backend `make` targets and service dashboards |
| [Frontend README](oj-front/README.md) | Frontend scripts and structure |
| [Judge README](oj-judge/README.md) | Judge configuration and local builds |

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request, and report security issues privately as described in [SECURITY.md](SECURITY.md).

## Team

SUST OJ was built by students of Shahjalal University of Science and Technology:

- MD Gaziur Rahman Noor
- Shahnoor Islam Prantik
- Muhtaseem Al Mahmud
- Hossain Mohammad Nahdi
- Sheikh Ibnul Islam

## License

No license has been chosen yet. Until one is added, all rights are reserved by the authors.
