# Template: langchain-api

Stack: TypeScript on Node.js with LangGraph (`@langchain/langgraph`),
HTTP/JSON only. In-process graph, SQLite-backed checkpointer, offline
stub model when no key is set. Node 22.18.0 or later; exact versions in
`templates/langchain-api/app/package.json`.

## Scaffold (`templates/langchain-api/app/`, copied to the deployment)

- `src/main.ts` — entrypoint: reads `DB_PATH`/`SOCKET_PATH` from the
  environment (injected by `start`; the app never derives paths), opens
  the DB, serves the API on the unix socket.
- `src/server.ts` — routes: platform contract (`GET /healthz`,
  `GET /info`, `GET /openapi.json`) plus counter routes (`POST
  /sessions`, `POST /sessions/:id/turns`, `GET
  /sessions/:id/state`).
- `src/graph.ts` — StateGraph with a single `core` node: adds the step
  delta to the running count. No interrupts, so every step replays from
  the checkpointer.
- `src/saver.ts` — `SqliteSaver`, a `BaseCheckpointSaver` over
  `node:sqlite` mirroring `MemorySaver` semantics (tables owned by
  migrations, applied by the harness, never here).
- `src/model.ts` — one prompt-in/text-out helper (`invokeModel`);
  deterministic offline stub when `LLM_API_KEY` is unset, called by no
  route. Future nodes call it as they grow.
- `src/db.ts`, `src/env.ts` — row helpers plus env-only config.
- `migrations/0001_init.up/down.sql` — sessions and checkpoint tables
  (golang-migrate file convention).
- `gen/openapi.json` — committed spec, served verbatim at
  `GET /openapi.json`.
- `e2e/core.test.ts` — node:test flow via `E2E_BASE_URL` (or one
  `E2E_APP_*`), same resolution rule as the goa e2e.
- `.example.env` — documents app env: injected `{{DB_PATH}}`/`{{SOCKET_PATH}}`
  (never set here) plus settable tunables (`LOG_LEVEL`, `LLM_*`). Copied
  to `.env` at scaffold; the app never reads this file directly.
- `README.md`, `AGENTS.md` — scaffold, run, wire, and test commands for coding agents.

## Build and guarantees

- `tsc -b` (app plus e2e projects) emits `dist/`; build writes a
  generated `bin/api` node launcher (atomic promotion) that runs the
  deployment's own `dist/` plus `node_modules` in place — 90M of deps
  are never copied per build, and dev copies run the same stable build
  goa APIs do.
- Health: `GET /healthz` returns 200 plus `{"status":"ok"}` (assumed shape).
- Info: `GET /info` returns `id`, `template`, `templateVersion` (all injected
  env, so always truthful). Permanent endpoint, asserted by e2e.
- Spec: `GET /openapi.json` is byte-identical to `gen/openapi.json`
  (check asserts this; template-check asserts the contract paths exist).
- The server listens on its unix socket (acceptance criterion).
- Turns: each `POST /sessions/:id/turns` streams one graph step and
  returns `{count}`; `GET /sessions/:id/state` projects the
  checkpointed count (`{}` before the first turn).
