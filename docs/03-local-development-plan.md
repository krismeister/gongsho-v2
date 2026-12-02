# Local development implementation plan

*AI application platform | Bootstrap to self-development*

*Version 0.3 • Delivery roadmap • 2 December 2026*

## Decision log (v0.3 — 2 Dec 2026)

- Reset to clean tree; prior harness on branch archive/harness-20261202, tag harness-final. Live sources remain in sibling ../apps, DBs in ../data.
- v0.1 rescoped CLI-first: A+B+C+E1-E2. D (GUI D1-D4) + E3-E5 (gate/promotion/recovery) move to v0.2 behind an architecture checkpoint. superlocal.docker.compose noted for v0.2.
- Module: github.com/krismeister/gongsho-v2. OpenCode pinned v2.4.3 (vendored OpenAPI at C-start).
- SQL v0.1: trusted-projects-only (hole documented). Snapshots via Backup API or VACUUM INTO; raw cp of live WAL forbidden.
- Identity + snapshots swap at compile time (-tags local vs default, fail closed). P1/P2 frozen as DRAFT until E passes.
- docs/ is current truth, rewritten in place; superseded versions frozen in docs/_archive/.
- v0.3 adds stage/lifecycle visuals + tightened CLI contract; no scope change.

## 1. Objective and release gate

Deliver a local builder that can safely modify, test and promote a candidate of itself. Do not wait for public hosting infrastructure. The first useful version must let one developer use OpenCode to improve the platform's source in an isolated workspace while the last known-good platform remains operational.

v0.1 is CLI-first: P0 runtime + local dev + CLI coding agent + E1-E2. v0.2 adds the GUI + gate + compose behind an architecture checkpoint.

| **Workstream** | **v0.1 CLI-first** | **v0.2 GUI+gate+compose** |
| --- | --- | --- |
| P0 runtime | Go WASI fixture, wazero, versioned host calls, SQLite, logs | Same, hardened SQL enforcement decision |
| Local development | Project Git repo, CLI, workspace, migration adapter, preview, tests | Same, plus superlocal.docker.compose |
| Coding agent | Headless OpenCode v2.4.3 session, prompt/cancel, CLI streaming | Normalized SSE, reconnect/retention, GUI timeline (D) |
| Builder UI | CLI-driven preview/diff/approval; DTOs defined in B | D1-D4 GUI: projects, conversation, preview/logs, diff + approval |
| Self-development | E1-E2: platform_native checkout, CLI preview | E3-E5: independent gate, atomic switch, rollback, recovery CLI |
| Compose | Deferred | superlocal.docker.compose → v0.2 |

```mermaid
flowchart LR
    subgraph V01["v0.1 CLI-first"]
        A[A: WASI runtime - fixture + wazero + ABI + SQLite]
        B[B: local dev - manifest + migrate + preview + CLI]
        C[C: sandbox - Docker + OpenCode v2.4.3 + lease]
        E12[E1-E2: self-preview - platform_native candidate CLI-driven]
        A --> B --> C --> E12
    end
    subgraph V02["v0.2 after checkpoint"]
        D[D: builder GUI - D1 projects/status, D2 conversation, D3 preview/logs, D4 diff/approval]
        E345[E3-E5: gate + promote - validate + switch + rollback]
        COMP[superlocal.docker.compose - reproducible dev]
        E12 --> D --> E345
    end
    CHECK{{architecture checkpoint}} -.-> D
```

Defer user login, billing, Redis/BullMQ, Flowise, PostgreSQL, Turso (wired adapter), managed Git, cloud sandboxes, Linode, DNS/TLS, load balancers and Kubernetes. A local fixed identity (build-tag `local` only) and isolated scope are sufficient; model API calls may still incur cost. Use the existing migration mechanism via a small adapter rather than replacing it.

Module: `github.com/krismeister/gongsho-v2`. Toolchain versions recorded at A1, not invented here.

## 2. Repository and development environment

Post-reset tree is platform-style. `tools/` + old `templates/` + `proxy/` are gone (prior harness lives on `archive/harness-20261202` / `harness-final`). Live sources remain in sibling `../apps`, DBs in `../data` — out of scope, do not touch.

```
gongsho_v2/
  cmd/{platform,supervisor,wasm-worker}/
  sdk/go/            # app, db, identity, log; versioned ABI
  internal/{host,services,projects,sandbox,opencode,release}/
  internal/{identity,snapshots}/  # build-tag split (local vs default)
  templates/{wasm-app,platform-project}/
  tests/{conformance,integration,e2e}/
  docs/              # summary, SDK spec, plan, decisions (current truth)
  docs/_archive/     # frozen superseded versions
  Dockerfile.dev     # pinned Go/Node/OpenCode/Playwright (superlocal.docker.compose in v0.2)
  Makefile           # repeatable bootstrap and validation (both tag matrices)
```

Start with one platform repository, separate from generated project repositories. Keep commands and dependencies pinned. Use Docker for workspace isolation and reproducible builds; the trusted supervisor can initially be a native Go executable running on the developer's machine.

A generated project has its own ui/, api/, database/, tests/, agents/ (later), platform.json, dependency lockfiles and AGENTS.md. Its workspace may be destroyed; its Git branch, snapshots, agent session and artifacts are stored outside the container. Keep platform-specific management commands outside the editable workspace.

## 3. Milestones A and B: build the smallest vertical slice

| **ID** | **Implementation work** | **Completion evidence** |
| --- | --- | --- |
| A1 | Initialize Go module `github.com/krismeister/gongsho-v2`, SDK types, build scripts, pinned dependencies, fixture app. Record toolchain versions. | Reproducible checkout and build. |
| A2 | Compile Go command module to WASI. Run in wazero with stdin/stdout envelope. | GET /health returns JSON via actual Wasm. |
| A3 | Implement platform_v1 imports, handles, typed errors, limits and native fake transport. | ABI conformance tests pass; one call is executed once. |
| A4 | Implement SQLite adapter (trusted-projects-only in v0.1), scoped DB pools, query/exec/batch, logging and identity. | CRUD, rollback, denial and concurrency tests pass. |
| B1 | Add project manifest, template and local project registry. | Create project with Git repo and reproducible file tree. |
| B2 | Implement migration adapter, Snapshooter interface + local file impl, seed/reset and distinct preview/test DBs. Turso stub second slice. CLI build/validate emit promote-compatible shapes. | Migrate, test, reset; preview data unchanged by tests. |
| B3 | Implement Vite preview, Wasm reload and API proxy. | One browser form creates record through actual Wasm. |
| B4 | Add CLI status/logs/build/test/validate and Playwright integration. | Developer can drive whole cycle manually without AI. |

```mermaid
flowchart TD
    INIT["platform init project"] --> DEV["platform dev start"]
    DEV --> MIG["platform db migrate/seed"]
    MIG --> API["platform api build/reload"]
    API --> PREV["browser preview - Vite + Wasm worker"]
    PREV --> TEST["platform test api/ui/all - isolated test DB"]
    TEST -->|pass| BUILD["platform build - commit + hashes"]
    TEST -->|fail| FIX["fix + reload"]
    FIX --> PREV
    BUILD --> VAL["platform validate - DTO check"]
    VAL -->|v0.1: advisory| CAND["E1-E2 candidate preview"]
    VAL -->|v0.2: gate E3| PROM["promote/rollback"]
```

### B2 snapshot seam (build-selected)

B2 owns the `Snapshooter` interface + file impl. Turso download wiring is the second slice of B2. CLI `build`/`validate` emit future promote-compatible shapes (commit + artifact hashes) so E3-E5 can consume them unchanged in v0.2. B exit + preview-DB isolation via safe snapshot (Backup API or VACUUM INTO, never raw WAL cp).

Both splits swap at compile time via `-tags local`, never via guest input or runtime config in v0.1. Default build (no tags) fails closed.

Identity — internal/identity/:
  provider.go (no tag): Scope{ProjectID, Environment, ReleaseID, RequestID, UserID}; Provider interface{ Resolve(ctx, RequestMeta)(Scope,error); Mode() string }
  fixed.go (//go:build local): New() returns fixed super-admin for superlocal dev only.
  scoped.go (//go:build !local): New() returns scoped-from-config; NewFixed() returns error "fixed identity unavailable in this build".
  Supervisor with default build + identity_mode:fixed must refuse to start (named error, no fallback). Guest sdk/go/identity unchanged.
  Tests: `go test -tags local ./internal/identity/` fixed resolves; `go test ./internal/identity/` fixed unavailable, scoped rejects empty scope.

Snapshots — internal/snapshots/:
  snapshots.go (no tag): Snapshooter interface{ Snapshot(ctx, dbPath, destPath) error; Restore(ctx, snapPath, dbPath) error }
  file.go (//go:build local): MUST use SQLite Backup API or VACUUM INTO. Raw cp of live WAL forbidden.
  turso.go (//go:build !local): versioned DB via Turso, download to destPath. v0.1: stub returns NOT_SUPPORTED; full wiring second slice of B2.
  CLI calls the interface, never branches on tags.

Build wiring (Makefile):
  build-local: go build -tags local ./... | build: go build ./...
  test-local: go test -tags local ./... | test: go test ./...
  CI runs both matrices. Dockerfile.dev (later superlocal.docker.compose) uses build-local; server-dev uses plain build.

### Milestone A exit test

A tiny Go application receives an HTTP request, inserts a row, reads it back and emits a structured log using only the SDK. Two requests can write concurrently without corrupting data. An infinite loop, invalid memory access, forbidden SQL and unauthorized project access are handled without terminating the supervisor. Record cold/warm startup and RSS measurements. Use a fresh guest per request, cached compiled modules and bounded invocation resources.

### Milestone B exit test

From a clean checkout, a single documented bootstrap command creates the workspace, starts the UI/API, applies migrations and shows a functional preview. Run an API test and Playwright end-to-end test against a separate test DB. Deliberately break a schema migration and recover via safe snapshot; verify the preview DB and other project DBs were not affected. Repeat after stopping and restarting the workspace. Preview-DB isolation is via Backup API / VACUUM INTO, never raw WAL cp.

### Proposed CLI (management plane, not guest SDK)

all commands support --json (JSON on stdout, human text otherwise); errors to stderr as ok:false + code/message; exit 0 ok, 2 usage, 3 validation/test failure, 4 infra. Promote/rollback DTOs defined in B and enforced in v0.2: project_id, commit, api_sha256, ui_sha256, schema_version, idempotency_key; stale-approval rejection on hash mismatch.

| Command | Purpose | Key flags | JSON out |
|---|---|---|---|
| platform init <project> | scaffold repo + manifest + template | --kind wasm_app OR platform_native, --path | ok, project_id, path |
| platform dev start/stop/status/logs | supervise processes | start --port --metadata_db; logs --follow --tail N | state, preview_url, draft_commit, session_id |
| platform api build/reload | compile + activate draft Wasm | build --out dist/; reload --watch | artifact, sha256, sdk, abi, go |
| platform db migrate/seed/snapshot/restore/reset | data lifecycle (draft/test only) | snapshot --dest, restore --snap, reset --yes | schema_version, snapshot_path |
| platform test api/ui/all | isolated test DB + reports | --db test, --report junit OR json | passed, failed, report_path |
| platform build | immutable candidate artifacts | --freeze | commit, api_sha256, ui_sha256, schema_version |
| platform validate | DTO + acceptance check (gate in v0.2) | --candidate <commit> | ok, gate_report, failures[] |

## 4. Milestone C: isolated OpenCode development workspace

| **ID** | **Implementation work** | **Completion evidence** |
| --- | --- | --- |
| C1 | Prebuild dev image with pinned toolchains, OpenCode, platform CLI and Chromium. | Fresh sandbox starts with no reinstall of core tools. |
| C2 | Mount only draft project and dedicated state; run as unprivileged user. | Sandbox cannot read stable DB, host secrets or Docker socket. |
| C3 | Start Vite/API/test helpers deterministically; start headless OpenCode privately. | Readiness, restart, cancellation and process logs work. |
| C4 | Add Go OpenCode adapter (v2.4.3, vendored OpenAPI at C-start): create/list session, prompt, cancel, subscribe, restore history. Normalize message.delta, tool.start/finish, build/test.result, session.status, run.error/end from that snapshot. | Two turns and a reconnect preserve session context. |
| C5 | Add AGENTS.md instructions and Playwright MCP / CLI tools. | Agent changes UI/API, runs tests and repairs a deliberate failure. |
| C6 | Persist Git commits, source, state and bounded artifacts; reconcile after restarts. | Delete container, reopen saved project and resume work. |

```mermaid
stateDiagram-v2
    [*] --> CREATED
    CREATED --> STARTING
    STARTING --> READY
    READY --> BUSY : prompt received
    BUSY --> READY : run end
    READY --> STOPPING : stop
    STOPPING --> STOPPED
    STARTING --> FAILED : startup error
    FAILED --> STARTING : explicit restart
    STOPPED --> [*]
    note right of BUSY : one active run per session; lease per project
```

Start OpenCode using its supported headless server command for the pinned release v2.4.3 (for versions supporting it, opencode serve --hostname 127.0.0.1 --port 4096). Vendor the OpenAPI snapshot at C-start; generate the adapter from or verify against that snapshot — upstream endpoints and event shapes can change. Normalize only the event names listed in C4 from that snapshot. A sandbox-side agent or private channel allows the supervisor to communicate with the loopback server. Do not expose OpenCode directly to the browser or public network.

### Lifecycle and persistence

CREATED -> STARTING -> READY -> BUSY -> READY -> STOPPING -> STOPPED with FAILED recoverable by explicit restart. Only one active editing session per project at first. A per-project lease prevents two sessions from modifying the same draft branch and database. Persist source/checkpoints and session state before stopping; retain workspace on failed save. On restart reconcile registry against actual containers/processes. Never silently destroy unsaved changes.

OpenCode receives read/write workspace access and a restricted terminal. Its project instructions describe required build/migration/test commands, SDK conventions, preview URLs and constraints. Instructions are not a sandbox boundary. No production secrets, root, host filesystem mounts, unrestricted control-plane access or Docker socket. Restrict outbound network to required model and approved dependency endpoints where practical; use mock external integrations and scoped model credentials. Limit CPU/RAM/disk, concurrent builds and prompt budgets. Docker is a local development convenience; stronger isolation is required before external tenants.

## 5. Milestone D: local builder UI and management API (v0.2)

D1-D4 are v0.2, behind the architecture checkpoint. In v0.1 the same operations are CLI-driven; DTO shapes are defined in B.

The supervisor is a native Go service with a small React frontend. It should expose only local, project-scoped operations; no cloud account or customer auth required. Bind management HTTP to loopback, enforce allowed Host/Origin and reject cross-site mutations (local CSRF protection). Preview uses a separate origin; no permissive CORS or privileged cookies. Browser only talks to the supervisor/proxy, not OpenCode directly.

| **Proposed supervisor endpoint** | **Purpose** | **Introduced** |
| --- | --- | --- |
| GET/POST /v1/projects | List or create project; server allocates project path. | v0.1 CLI shape; GUI D1 in v0.2 |
| POST /v1/projects/{id}/start | Start/resume sandbox and preview. | v0.1 CLI; D1 GUI v0.2 |
| POST /v1/projects/{id}/stop | Save and stop workspace. | v0.1 CLI; D1 GUI v0.2 |
| POST /v1/projects/{id}/sessions | Create or attach coding session. | C + D2 v0.2 |
| POST /v1/sessions/{id}/messages | Submit prompt; return run ID; dedupe client message ID. | C + D2 v0.2 |
| GET /v1/sessions/{id}/events | SSE stream of normalized session events. | D1 v0.2 (SSE/reconnect/retention stays D1) |
| POST /v1/runs/{id}/cancel | Request cancellation; reconcile status. | C + D2 v0.2 |
| GET /v1/projects/{id}/status | Preview URL, runtime health and draft commit. | v0.1 CLI; D1/D3 GUI v0.2 |
| GET /v1/projects/{id}/diff | Git diff and checkpoint history. | v0.1 CLI; D4 GUI v0.2 |
| POST /v1/projects/{id}/validate | Run independent gate for candidate commit. DTO in B; gate E3 in v0.2. | DTO v0.1; GUI D4 + gate v0.2 |
| POST /v1/projects/{id}/promote | Explicit approval bound to validated artifact IDs (commit + hashes, stale-approval rejection, idempotency key). DTO in B. | DTO v0.1; GUI D4 + E4 v0.2 |
| POST /v1/projects/{id}/rollback | Activate compatible prior release or recovery flow. DTO in B. | DTO v0.1; GUI D4 + E5 v0.2 |

These are proposed internal contracts; DTO schemas (commit + hashes, stale-approval rejection, idempotency key) are defined in B during v0.1 so v0.2 reuses them. OpenAPI definition happens during D1 (v0.2). Prompt requests are asynchronous, with one running prompt per session; reject or queue subsequent prompts explicitly. SSE is a GET stream after prompt submission. Use named events such as message.delta, tool.start, tool.finish, build.result, test.result, session.status, run.error, run.end. Assign monotonically increasing per-session event IDs; persist bounded event history; reconnect with Last-Event-ID or fetch a transcript/status snapshot after retention gap. Flush immediately, heartbeat, handle client disconnect without duplicate execution; cancel is separate. Redact tool secrets and bound event sizes. Do not expose hidden model reasoning.

### UI delivery and acceptance (v0.2)

D1: projects list and workspace status (incl. SSE/reconnect/retention); D2: conversation + live event timeline + cancel; D3: preview and logs/test panels; D4: Git diff/checkpoint selection and validation result. Use a real browser test to create project, submit prompt, watch progress, inspect preview and reconnect. Run failed build and failed test cases so failures are obvious, actionable and never presented as success.

## 6. Milestone E: self-development and promotion

E1-E2 are v0.1 (platform_native separate checkout/ports/metadata, CLI preview). E3-E5 are v0.2 (gate, atomic switch, rollback, recovery CLI).

The first self-development target is the platform itself. Register it as a special trusted platform_native project, with native Go backend and React UI. It uses the same Git/workspace/OpenCode/testing system as ordinary wasm_app projects, but not the guest execution path. The candidate has its own configuration, DB, port and workspace. The stable supervisor's data and release control are not mounted into the candidate. Use explicit fixture data or a safe metadata snapshot to test migrations.

| **ID** | **Implementation work** | **Completion evidence** | **Scope** |
| --- | --- | --- | --- |
| E1 | Register platform repo and separate candidate checkout. | Stable UI can open platform project and start candidate. | v0.1 |
| E2 | Add candidate native build/test adapter; isolate candidate ports and metadata. CLI preview. | AI can change frontend and backend without touching stable process. | v0.1 |
| E3 | Independent validation: trusted tests, build/hash, schema check, browser smoke and security checks. | Failing candidate cannot promote even if its own tests are changed. | v0.2 |
| E4 | Promotion record and atomic active-version switch; readiness check; recovery command. | Successful candidate becomes active only after explicit approval. | v0.2 |
| E5 | Restore previous executable/image and compatible DB state; verify failure recovery. | Broken candidate rejected; last good builder can repair it. | v0.2 |

### Release protocol (v0.2 gate; shapes ready in v0.1)

1. Freeze candidate commit; rebuild in a clean, restricted environment using pinned dependencies. Capture output and artifact hashes. Validation runs a read-only trusted gate not editable by OpenCode. Record test report, schema version and migration identifiers.
2. Review diff, tests and candidate preview. Approve exact commit and hashes. Reject stale approval if any artifact or source changes. Save consistent stable metadata snapshot before an incompatible migration; design data-preserving migrations when feasible.
3. Stop/quiesce or route away from old writer as required; apply validated migrations to target data with your existing engine. Activate candidate release via atomic pointer/config switch. Run readiness and browser smoke tests. Keep previous binary/image and recovery instructions.
4. If promotion fails, restore last-known-good release. Restore a local metadata snapshot only with awareness of writes since snapshot; do not silently discard durable data. Record failure, preserve candidate and let the stable supervisor or recovery CLI reopen the draft.

### Definitive v0.1 acceptance scenario (CLI-first)

Using the stable builder CLI, ask OpenCode to add a small feature to the platform itself (e.g., a project search/filter backed by a Go endpoint). It edits the candidate repo, updates tests, runs build and Playwright, repairs a deliberately introduced regression, saves a Git checkpoint, displays a live candidate preview, and submits CLI validation. v0.2 repeats this with GUI promotion: approve promotion; verify the feature in the newly stable version. Then repeat with a deliberately broken candidate: it must fail validation (v0.2 gate) and the current platform remains usable. Restart the environment and demonstrate checkpoint/session recovery.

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

Backlog additions (v0.2): `superlocal.docker.compose` for reproducible local dev (Dockerfile.dev + prebuilt images + ports), GUI snapshot controls, promotion gate hardening.

## 9. Implementation references

- OpenCode API and instructions: [https://opencode.ai/docs/api](https://opencode.ai/docs/api) ; [https://opencode.ai/docs/instructions](https://opencode.ai/docs/instructions)
- Playwright testing: [https://playwright.dev/docs/test-webserver](https://playwright.dev/docs/test-webserver) ; [https://github.com/microsoft/playwright-mcp](https://github.com/microsoft/playwright-mcp)
- Go WASI: [https://go.dev/blog/wasi](https://go.dev/blog/wasi) ; wazero: [https://wazero.io/docs/](https://wazero.io/docs/)
- SQLite snapshot API: [https://sqlite.org/backup.html](https://sqlite.org/backup.html)
