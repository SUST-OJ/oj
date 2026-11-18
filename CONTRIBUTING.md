# Contributing to SUST OJ

Thanks for your interest in improving SUST OJ. Bug reports, fixes, new languages, docs and UI work are all welcome.

## Before you start

- For anything bigger than a small fix, open an issue first so we can agree on the approach.
- Report security vulnerabilities privately; see [SECURITY.md](SECURITY.md). Don't open public issues for them.
- Set up a local environment with the [development guide](docs/development.md).

## Workflow

1. Fork the repository and clone it with submodules:

   ```bash
   git clone --recurse-submodules https://github.com/<you>/oj.git
   ```

2. Create a branch from `main`, for example `feat/contest-mode` or `fix/submission-pagination`.
3. Make your change, with tests where it makes sense.
4. Run the checks for every service you touched (below).
5. Open a pull request against `main` that explains what changed and why. Add screenshots for UI changes.

`main` is the integration branch. Deployments happen from `prod`, which maintainers update.

## Checks

**Backend (`oj-back`)**

```bash
make lint     # go fmt + go vet
make test     # needs `make docker-dev-up` running first
```

**Frontend (`oj-front`)**

```bash
pnpm format   # Prettier
pnpm check    # svelte-check + TypeScript
pnpm build
```

**Judge (`oj-judge`)**

```bash
cargo fmt
cargo check
```

If you change a backend route or model, regenerate the frontend API types as described in [Regenerating API types](docs/development.md#regenerating-api-types) and commit the result.

## Conventions

- **Commits** follow [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `chore:`, `docs:`, `refactor:`, `test:`, with an optional scope such as `fix(judge):`.
- **Go** code is formatted with `gofmt`. Handlers live in `controllers/v1/<domain>`, routes in `routers/v1`, and every public endpoint carries Swagger annotations.
- **Svelte** components use Svelte 5 runes. Shared UI components live in `src/lib/components/UI`.
- **Database changes** always go through a new Goose migration. Never edit a migration that has already been merged.
- **Never render untrusted HTML.** Pass Markdown through `renderMarkdown` from `$lib/markdown`, and render plain text with `{value}` instead of `{@html value}`.
- **Never commit secrets.** `.env`, `*.tfvars` and Terraform state are git-ignored; keep real credentials out of manifests and examples.

## Dependencies

Dependabot opens weekly update PRs for Go modules, npm packages and Cargo crates. When you add a dependency, prefer well-maintained packages and commit the updated lockfile (`go.sum`, `pnpm-lock.yaml` or `Cargo.lock`).
