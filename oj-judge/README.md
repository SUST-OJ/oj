# SUST OJ: Judge

A Rust worker that consumes submissions from RabbitMQ, compiles and runs them inside [`ssandbox`](https://github.com/mdgaziur/ssandbox), and reports verdicts to the backend.

For how judging works, the language definitions and the custom checker contract, see [docs/judge.md](../docs/judge.md).

## Requirements

- Linux with cgroups v2, running as root, which in practice means the provided Docker image running `privileged`
- The `ssandbox` submodule checked out at `../ssandbox`

## Running

The judge is part of the root dev stack:

```bash
docker compose -f dev.compose.yml up --build judge
```

The image is built from the repository root because it needs both `oj-judge/` and `ssandbox/`:

```bash
docker build -f oj-judge/Dockerfile -t sustoj-judge .
```

## Developing on macOS

`.cargo/config.toml` sets the build target to `x86_64-unknown-linux-gnu`, so `cargo check` and rust-analyzer work on macOS. You can't link or run the binary natively, so test it in Docker.

```bash
cargo check
cargo fmt
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `BACKEND_URL` | `http://app:3437` | Backend base URL |
| `JUDGE_SECRET` | `judgesecret` | Must equal the backend's `JUDGE_SERVER_SECRET` |
| `RABBITMQ_URL` | `amqp://guest:guest@rabbitmq:5672` | RabbitMQ connection URL |
| `CONTAINERS_DIR` | `./containers` | Directory with per-language `container.json` files |
| `OTEL_COLLECTOR_ADDR` | `http://localhost:4317` | OTLP/gRPC endpoint for traces |
| `SERVICE_NAME` | `sustoj-judge` | Service name in traces |
| `RUST_LOG` | `info` | Log filter |

## Layout

```
src/
├── main.rs        Queue consumer, judging pipeline, tracing setup
├── backend.rs     HTTP client for the backend's /v1/judge API
├── container.rs   Compilation step
├── sandbox.rs     Wrapper around ssandbox
├── checker.rs     Default and custom checkers
└── config.rs      Environment config and container.json loading
containers/        One directory per language, each with a container.json
entrypoint.sh      Prepares cgroups v2 delegation, then starts the judge
```
