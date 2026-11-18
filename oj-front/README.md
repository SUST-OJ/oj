# SUST OJ: Frontend

The SUST OJ web app, built with [SvelteKit 3](https://svelte.dev/docs/kit), Svelte 5 runes and Tailwind CSS 4, and served in production by `@sveltejs/adapter-node`.

## Requirements

- Node.js 22.17 or newer
- pnpm 10 or newer
- A running backend (see the [development guide](../docs/development.md))

## Getting started

```bash
pnpm install
pnpm dev
```

The app runs at http://localhost:5173 and talks to the API at `PUBLIC_API_URL`, which defaults to `http://localhost:3437`.

## Scripts

| Command        | Description                                                                                 |
| -------------- | ------------------------------------------------------------------------------------------- |
| `pnpm dev`     | Start the Vite dev server with hot reload                                                   |
| `pnpm build`   | Build the production Node server into `build/`                                              |
| `pnpm preview` | Preview the production build                                                                |
| `pnpm check`   | Type-check with `svelte-check`                                                              |
| `pnpm lint`    | Check formatting (Prettier) and lint (ESLint)                                               |
| `pnpm format`  | Format all files with Prettier                                                              |
| `pnpm gen-api` | Regenerate `src/lib/api/openapi.json` and `schema.d.ts` from `../oj-back/docs/swagger.json` |

## Configuration

| Variable         | Default                 | Description                                                                                                   |
| ---------------- | ----------------------- | ------------------------------------------------------------------------------------------------------------- |
| `PUBLIC_API_URL` | `http://localhost:3437` | Backend base URL. Declared in `src/env.ts` and read at runtime, so the same build works in every environment. |
| `PORT`           | `3000`                  | Port for `node build`                                                                                         |

SvelteKit is configured in `vite.config.ts` (SvelteKit 3 no longer uses `svelte.config.js`).

## Project structure

```
src/
├── env.ts                  Runtime environment variable declarations
├── app.html                HTML shell (loads KaTeX and marked from jsDelivr, pinned with SRI)
├── lib/
│   ├── api/                Typed API client (openapi-fetch), generated schema, auth state
│   ├── components/         Shared UI components and the Monaco editor popup
│   ├── markdown.ts         Markdown rendering with DOMPurify sanitization
│   └── assets/             Logo and icons
└── routes/
    ├── problems/           Problem list and problem page (statement, submit, editorial)
    ├── submissions/        Submission list and per-testcase results
    ├── dashboard/          Admin and setter dashboard (problems, users, verification)
    ├── profile/, settings/ User profile, sessions, account settings
    └── login/, signup/, password-reset/
```

## Production build

```bash
pnpm build
PUBLIC_API_URL=https://example.com/api node build
```

The `Dockerfile` builds the same output in a multi-stage Node 22 image.

## Screenshots

|                                                                      |                                                                         |
| -------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| ![Problem list](static/pages-ss/problem-list.png)                    | ![Problem statement](static/pages-ss/problem-statement.png)             |
| ![Problem editing](static/pages-ss/admin-dashboard-problem-edit.png) | ![User management](static/pages-ss/admin-dashboard-user-management.png) |
