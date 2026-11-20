# AGENTS.md — API deployment (langchain-api)

TypeScript LangGraph counter foundation on a unix socket behind Caddy. Contract in `gen/openapi.json` (committed, served verbatim); counter graph in `src/graph.ts`; session counts in SQLite-backed graph state; flow tests in `e2e/`. Scope: this directory only — everything below is a path or command inside it.

## Build and test (from this dir)

- `sh <repo>/tools/pnpm exec tsc -b` (both app and e2e projects; `dist/` is build output, never committed).
- Running is the harness's job; see README for the direct fallback.
- Flow tests: `sh <repo>/tools/pnpm run test-e2e` with `E2E_BASE_URL` (or one `E2E_APP_*`) pointing at the deployment. Fully offline, no key needed.

## Contracts

- Env-only config: `SOCKET_PATH`, `DB_PATH`, `DEPLOYMENT_ID`, `TEMPLATE`, `TEMPLATE_VERSION` injected by `start`; `LOG_LEVEL`, `LLM_*` tunables. The app reads env, never files, and uses paths verbatim.
- Migrations: explicit step, never on boot; never edit a landed migration, add a new pair.
- Routes: `GET /healthz` (exactly `{"status":"ok"}`), `GET /info` (`id`, `template`, `templateVersion`), `GET /openapi.json` (byte-identical to `gen/openapi.json`), plus the counter routes in the spec.
- Graph: a single `core` node adds the step delta to the running count. No interrupts, so every step replays from the SQLite checkpointer.
- Socket-only server; Caddy strips the deployment prefix, so the app sees clean paths.

## Never touch

- `.gongsho-deployment.yaml` (harness-owned pin), `gen/` (served verbatim; edits need a spec reason).
