# Local development implementation plan

*AI application platform | Bootstrap to self-development*

*Version 0.1 • Delivery roadmap • 1 December 2026*

## 1. Objective and release gate

Deliver a local builder that can safely modify, test and promote a candidate of itself. Do not wait for public hosting infrastructure. The first useful version must let one developer use OpenCode to improve the platform's source in an isolated workspace while the last known-good platform remains operational.

| **Workstream** | **Required for local v0.1** |
| --- | --- |
| P0 runtime | Go WASI fixture, wazero, versioned host calls, SQLite, logs |
| Local development | Project Git repo, CLI, workspace, migration adapter, preview, tests |
| Coding agent | Headless OpenCode session, prompt/cancel, normalized SSE and recovery |
| Builder UI | Projects, conversation, preview, logs/tests, diff and approval |
| Self-development | Stable supervisor + native candidate, independent validation, rollback |

Defer user login, billing, Redis/BullMQ, Flowise, PostgreSQL, Turso, managed Git, cloud sandboxes, Linode, DNS/TLS, load balancers and Kubernetes. A local fixed identity and isolated scope are sufficient; model API calls may still incur cost. Use the existing migration mechanism via a small adapter rather than replacing it.

## 2. Repository and development environment

Start with one platform repository, separate from generated project repositories. Keep commands and dependencies pinned. Use Docker for workspace isolation and reproducible builds; the trusted supervisor can initially be a native Go executable running on the developer's machine.

```
platform/
  cmd/{platform,supervisor,wasm-worker}/
  sdk/go/            # app, db, identity, log; versioned ABI
  internal/{host,services,projects,sandbox,opencode,release}/
  builder-ui/        # React + TypeScript
  templates/{wasm-app,platform-project}/
  tests/{conformance,integration,e2e}/
  docs/              # summary, SDK spec, plan, decisions
  Dockerfile.dev     # pinned Go/Node/OpenCode/Playwright
  Makefile           # repeatable bootstrap and validation
```

A generated project has its own ui/, api/, database/, tests/, agents/ (later), platform.json, dependency lockfiles and AGENTS.md. Its workspace may be destroyed; its Git branch, snapshots, agent session and artifacts are stored outside the container. Keep platform-specific management commands outside the editable workspace.

## 3. Milestones A and B: build the smallest vertical slice

| **ID** | **Implementation work** | **Completion evidence** |
| --- | --- | --- |
| A1 | Initialize Go module, SDK types, build scripts, pinned dependencies, fixture app. | Reproducible checkout and build. |
| A2 | Compile Go command module to WASI. Run in wazero with stdin/stdout envelope. | GET /health returns JSON via actual Wasm. |
| A3 | Implement platform_v1 imports, handles, typed errors, limits and native fake transport. | ABI conformance tests pass; one call is executed once. |
| A4 | Implement SQLite adapter, scoped DB pools, query/exec/batch, logging and identity. | CRUD, rollback, denial and concurrency tests pass. |
| B1 | Add project manifest, template and local project registry. | Create project with Git repo and reproducible file tree. |
| B2 | Implement migration adapter, local snapshots, seed/reset and distinct preview/test DBs. | Migrate, test, reset; preview data unchanged by tests. |
| B3 | Implement Vite preview, Wasm reload and API proxy. | One browser form creates record through actual Wasm. |
| B4 | Add CLI status/logs/build/test/validate and Playwright integration. | Developer can drive whole cycle manually without AI. |

### Milestone A exit test

A tiny Go application receives an HTTP request, inserts a row, reads it back and emits a structured log using only the SDK. Two requests can write concurrently without corrupting data. An infinite loop, invalid memory access, forbidden SQL and unauthorized project access are handled without terminating the supervisor. Record cold/warm startup and RSS measurements. Use a fresh guest per request, cached compiled modules and bounded invocation resources.

### Milestone B exit test

From a clean checkout, a single documented bootstrap command creates the workspace, starts the UI/API, applies migrations and shows a functional preview. Run an API test and Playwright end-to-end test against a separate test DB. Deliberately break a schema migration and recover via snapshot; verify the preview DB and other project DBs were not affected. Repeat after stopping and restarting the workspace.

### Proposed CLI (management plane, not guest SDK)

```
platform init <project>             # create repo/template/manifest
platform dev start|stop|status|logs # supervise project processes
platform api build|reload          # compile and activate draft Wasm
platform db migrate|seed|snapshot|restore|reset
platform test api|ui|all           # isolated test DB, reports
platform build                    # immutable candidate artifacts
platform validate                 # run external acceptance gate
```

Commands resolve project and environment from supervisor configuration. db restore/reset is local draft/test only. Publish and stable-platform promotion require explicit operator authorization outside OpenCode's terminal. CLI should support --json output, structured errors, exit codes, timeouts and redacted logs.

## 4. Milestone C: isolated OpenCode development workspace

| **ID** | **Implementation work** | **Completion evidence** |
| --- | --- | --- |
| C1 | Prebuild dev image with pinned toolchains, OpenCode, platform CLI and Chromium. | Fresh sandbox starts with no reinstall of core tools. |
| C2 | Mount only draft project and dedicated state; run as unprivileged user. | Sandbox cannot read stable DB, host secrets or Docker socket. |
| C3 | Start Vite/API/test helpers deterministically; start headless OpenCode privately. | Readiness, restart, cancellation and process logs work. |
| C4 | Add Go OpenCode adapter: create/list session, prompt, cancel, subscribe, restore history. | Two turns and a reconnect preserve session context. |
| C5 | Add AGENTS.md instructions and Playwright MCP / CLI tools. | Agent changes UI/API, runs tests and repairs a deliberate failure. |
| C6 | Persist Git commits, source, state and bounded artifacts; reconcile after restarts. | Delete container, reopen saved project and resume work. |

Start OpenCode using its supported headless server command for the pinned release (for versions supporting it, opencode serve --hostname 127.0.0.1 --port 4096). A sandbox-side agent or private channel allows the supervisor to communicate with the loopback server. Do not expose OpenCode directly to the browser or public network. Generate the adapter from or verify against the pinned server's OpenAPI schema; upstream endpoints and event shapes can change.

### Lifecycle and persistence

CREATED -> STARTING -> READY -> BUSY -> READY -> STOPPING -> STOPPED with FAILED recoverable by explicit restart. Only one active editing session per project at first. A per-project lease prevents two sessions from modifying the same draft branch and database. Persist source/checkpoints and session state before stopping; retain workspace on failed save. On restart reconcile registry against actual containers/processes. Never silently destroy unsaved changes.

OpenCode receives read/write workspace access and a restricted terminal. Its project instructions describe required build/migration/test commands, SDK conventions, preview URLs and constraints. Instructions are not a sandbox boundary. No production secrets, root, host filesystem mounts, unrestricted control-plane access or Docker socket. Restrict outbound network to required model and approved dependency endpoints where practical; use mock external integrations and scoped model credentials. Limit CPU/RAM/disk, concurrent builds and prompt budgets. Docker is a local development convenience; stronger isolation is required before external tenants.

## 5. Milestone D: local builder UI and management API

The supervisor is a native Go service with a small React frontend. It should expose only local, project-scoped operations; no cloud account or customer auth required. Bind management HTTP to loopback, enforce allowed Host/Origin and reject cross-site mutations (local CSRF protection). Preview uses a separate origin; no permissive CORS or privileged cookies. Browser only talks to the supervisor/proxy, not OpenCode directly.

| **Proposed supervisor endpoint** | **Purpose** |
| --- | --- |
| GET/POST /v1/projects | List or create project; server allocates project path. |
| POST /v1/projects/{id}/start | Start/resume sandbox and preview. |
| POST /v1/projects/{id}/stop | Save and stop workspace. |
| POST /v1/projects/{id}/sessions | Create or attach coding session. |
| POST /v1/sessions/{id}/messages | Submit prompt; return run ID; dedupe client message ID. |
| GET /v1/sessions/{id}/events | SSE stream of normalized session events. |
| POST /v1/runs/{id}/cancel | Request cancellation; reconcile status. |
| GET /v1/projects/{id}/status | Preview URL, runtime health and draft commit. |
| GET /v1/projects/{id}/diff | Git diff and checkpoint history. |
| POST /v1/projects/{id}/validate | Run independent gate for candidate commit. |
| POST /v1/projects/{id}/promote | Explicit approval bound to validated artifact IDs. |
| POST /v1/projects/{id}/rollback | Activate compatible prior release or recovery flow. |

These are proposed internal contracts; define DTO schemas in OpenAPI during D1. Prompt requests are asynchronous, with one running prompt per session; reject or queue subsequent prompts explicitly. SSE is a GET stream after prompt submission. Use named events such as message.delta, tool.start, tool.finish, build.result, test.result, session.status, run.error, run.end. Assign monotonically increasing per-session event IDs; persist bounded event history; reconnect with Last-Event-ID or fetch a transcript/status snapshot after retention gap. Flush immediately, heartbeat, handle client disconnect without duplicate execution; cancel is separate. Redact tool secrets and bound event sizes. Do not expose hidden model reasoning.

### UI delivery and acceptance

D1: projects list and workspace status; D2: conversation + live event timeline + cancel; D3: preview and logs/test panels; D4: Git diff/checkpoint selection and validation result. Use a real browser test to create project, submit prompt, watch progress, inspect preview and reconnect. Run failed build and failed test cases so failures are obvious, actionable and never presented as success.

## 6. Milestone E: self-development and promotion

The first self-development target is the platform itself. Register it as a special trusted platform_native project, with native Go backend and React UI. It uses the same Git/workspace/OpenCode/testing system as ordinary wasm_app projects, but not the guest execution path. The candidate has its own configuration, DB, port and workspace. The stable supervisor's data and release control are not mounted into the candidate. Use explicit fixture data or a safe metadata snapshot to test migrations.

| **ID** | **Implementation work** | **Completion evidence** |
| --- | --- | --- |
| E1 | Register platform repo and separate candidate checkout. | Stable UI can open platform project and start candidate. |
| E2 | Add candidate native build/test adapter; isolate candidate ports and metadata. | AI can change frontend and backend without touching stable process. |
| E3 | Independent validation: trusted tests, build/hash, schema check, browser smoke and security checks. | Failing candidate cannot promote even if its own tests are changed. |
| E4 | Promotion record and atomic active-version switch; readiness check; recovery command. | Successful candidate becomes active only after explicit approval. |
| E5 | Restore previous executable/image and compatible DB state; verify failure recovery. | Broken candidate rejected; last good builder can repair it. |

### Release protocol

1. Freeze candidate commit; rebuild in a clean, restricted environment using pinned dependencies. Capture output and artifact hashes. Validation runs a read-only trusted gate not editable by OpenCode. Record test report, schema version and migration identifiers.
2. Review diff, tests and candidate preview. Approve exact commit and hashes. Reject stale approval if any artifact or source changes. Save consistent stable metadata snapshot before an incompatible migration; design data-preserving migrations when feasible.
3. Stop/quiesce or route away from old writer as required; apply validated migrations to target data with your existing engine. Activate candidate release via atomic pointer/config switch. Run readiness and browser smoke tests. Keep previous binary/image and recovery instructions.
4. If promotion fails, restore last-known-good release. Restore a local metadata snapshot only with awareness of writes since snapshot; do not silently discard durable data. Record failure, preserve candidate and let the stable supervisor or recovery CLI reopen the draft.

### Definitive v0.1 acceptance scenario

Using the stable builder, ask OpenCode to add a small feature to the platform itself (e.g., a project search/filter backed by a Go endpoint). It edits the candidate repo, updates tests, runs build and Playwright, repairs a deliberately introduced regression, saves a Git checkpoint, displays a live candidate preview, and submits validation. Approve promotion; verify the feature in the newly stable version. Then repeat with a deliberately broken candidate: it must fail validation and the current platform remains usable. Restart the environment and demonstrate checkpoint/session recovery.

## 7. Test, operational and data requirements

| **Test suite** | **Minimum checks** |
| --- | --- |
| SDK conformance | Real Wasm invocation, JSON transport, typed values, RPC bounds, timeout/trap, old artifact compatibility |
| DB integration | Existing migration adapter, clean schema, snapshot consistency, independent DBs, atomic batch rollback, write contention |
| Workspace lifecycle | Start/stop/failed startup, cleanup, persistence, lease, restart reconciliation, bounded resource use |
| AI integration | Prompt/cancel, stream reconnect, session restoration, diagnostic evidence, no secret leakage |
| Browser E2E | CRUD workflow, live preview, test failure display, candidate approval, reload, stable/candidate isolation |
| Promotion recovery | Commit/hash binding, external gate, migration failure, readiness failure, manual rollback and recovery CLI |

Keep metadata tables small: projects (id, kind, repo path, main/draft refs), workspaces (project, state, lease, preview, session ID), sessions (project, engine session ID, state), runs (session, message ID, status), events (session, sequence, payload), releases (project, commit, artifact hashes, SDK/ABI, schema, gate report, status). Add timestamps and unique constraints; don't store tokens or DB passwords in these tables. Use separate preview/test SQLite files and an immutable baseline. Use SQLite Backup API or VACUUM INTO rather than copying a live WAL database. Generate test data from migration scripts and synthetic seeds by default.

### Decision points / scope control

- Prove Go WASI ABI and wazero before UI investment; if the guest toolchain cannot support required workloads, revise that adapter without changing the supervisor architecture.
- Implement only SDK P0 until the first self-development milestone; storage/outbound calls, agents and other capabilities follow demonstrated need.
- Benchmark local resource consumption before choosing cloud instance sizes; use a few representative apps, record p50/p95 and peak memory, not theoretical throughput.
- Keep migration adapter integration, OpenCode pinned-version APIs and session backup/restore as explicit engineering tasks; their exact current interfaces must be verified in code.
- Treat public hosting as a distinct security release. Harden sandbox/worker isolation, tenant auth, credentials, quotas, abuse controls, backups, licensing and threat-model testing before opening it to customers.

## 8. First backlog after self-development

Use the platform to build its own database explorer, richer Git history, snapshot controls, regression reports, then Flowise integration, Turso adapters and cloud sandbox provisioning. Only later add hosted gateway, auth/RBAC, tenancy, billing, Redis queue mode and LKE as measured usage warrants them.

## 9. Implementation references

- OpenCode API and instructions: [https://opencode.ai/docs/api](https://opencode.ai/docs/api) ; [https://opencode.ai/docs/instructions](https://opencode.ai/docs/instructions)
- Playwright testing: [https://playwright.dev/docs/test-webserver](https://playwright.dev/docs/test-webserver) ; [https://github.com/microsoft/playwright-mcp](https://github.com/microsoft/playwright-mcp)
- Go WASI: [https://go.dev/blog/wasi](https://go.dev/blog/wasi) ; wazero: [https://wazero.io/docs/](https://wazero.io/docs/)
- SQLite snapshot API: [https://sqlite.org/backup.html](https://sqlite.org/backup.html)
