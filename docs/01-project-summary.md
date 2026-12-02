# Project summary

*AI application platform | Architecture and product direction*

*Version 0.3 • Local-first architecture • 2 December 2026*

## Decision log (v0.2 — 2 Dec 2026)

- Reset to clean tree; prior harness on branch archive/harness-20261202, tag harness-final. Live sources remain in sibling ../apps, DBs in ../data.
- v0.1 rescoped CLI-first: A+B+C+E1-E2. D (GUI D1-D4) + E3-E5 (gate/promotion/recovery) move to v0.2 behind an architecture checkpoint. superlocal.docker.compose noted for v0.2.
- Module: github.com/krismeister/gongsho-v2. OpenCode pinned v2.4.3 (vendored OpenAPI at C-start).
- SQL v0.1: trusted-projects-only (hole documented). Snapshots via Backup API or VACUUM INTO; raw cp of live WAL forbidden.
- Identity + snapshots swap at compile time (-tags local vs default, fail closed). P1/P2 frozen as DRAFT until E passes.
- docs/ is current truth, rewritten in place; superseded versions frozen in docs/_archive/.

## 1. Product vision

Build an AI-powered application development and hosting platform where a user describes an application and an autonomous coding agent produces, runs, tests and improves its UI, APIs, database migrations and, eventually, AI agents. Each project owns its source and release history; published workloads can later share elastic execution infrastructure.

The immediate objective is **dogfooding**: deliver a local development system capable of being used to develop the platform itself. A commercial hosting service is a later milestone, not a prerequisite.

## 2. Definition of the first release

In v0.1 the developer drives a local builder from the CLI: opens the platform project, sends a prompt to OpenCode, follows progress in the terminal, checks a live preview of a separate candidate version, reviews tests and a Git diff, and explicitly approves a validated change via CLI. If the candidate fails, the working builder remains available. The same system can create and run an ordinary generated application. The GUI builder flow (open/select/watch/approve in browser) lands in v0.2.

v0.1 is CLI-first. v0.2 adds the GUI, promotion gate, and compose behind an architecture checkpoint.

| **v0.1 CLI-first (A+B+C+E1-E2)** | **v0.2 GUI+gate+compose (D+E3-E5, checkpoint)** |
| --- | --- |
| Single developer, local-only access; injected identity (build-tag split) | Login, account management, RBAC and billing (still deferred past v0.2 unless checkpoint approves) |
| Per-project Git repo and one active draft workspace, driven via CLI | Builder UI D1-D4: projects, conversation timeline, preview/logs panels, diff + approval |
| React/TypeScript UI, Go APIs compiled to WASI, wazero | Same, plus superlocal.docker.compose for reproducible dev |
| SQLite per project/environment via trusted-projects-only SQL; existing migration engine | Hardened SQL enforcement or continued trusted-only with explicit sign-off |
| OpenCode v2.4.3 server, CLI streaming progress, Playwright tests | Normalized SSE event stream, reconnect/retention, browser-driven approval |
| Local artifact storage, manual CLI-driven preview; build/validate emit promote-compatible shapes | Independent validation gate E3, atomic promotion switch E4, rollback/recovery CLI E5 |
| Snapshots via Backup API or VACUUM INTO; raw WAL cp forbidden | Turso download path wired (second slice of B2); versioned DB snapshots |

Explicitly deferred past v0.2: public hosting, regions, autoscaling, Kubernetes, managed Git, team collaboration, Flowise customer-agent hosting, Redis/BullMQ, automated public deployments, CDN, wildcard DNS/TLS.

## 3. Principles

- Deliver one working vertical slice before implementing a comprehensive SDK; extend the platform using that slice.
- Make generated code portable: thin, versioned SDK; capabilities implemented in the trusted host or replaceable service adapters.
- Treat development workspaces as disposable, source and checkpoints as durable, and release records as immutable.
- Keep the supervisor, privileged credentials, release approval and validation outside the code being edited.
- Use real browser and Wasm integration tests, not just an AI claim of success.

## 4. Architecture: local first

The trusted control plane is a native Go application. It owns project registration, workspace lifecycle, OpenCode integration, preview routing and release promotion. It does not run as a guest Wasm application. A separate worker executes generated code, and the UI is an ordinary React app. For local dogfooding, the platform's own native Go backend is a trusted project type with a separate candidate process/container.

```
Developer browser
  |  local builder UI + management API + SSE
  v
Stable Go supervisor  (native; outside draft workspace)
  |-- SQLite metadata / Git / immutable local artifacts
  |-- OpenCode API adapter / session event journal
  |-- Sandbox lifecycle / preview proxy / promotion gate
  |
  +--> Project-specific Docker workspace (isolated)
         OpenCode + platform CLI + Git + Playwright
         Vite UI + draft API worker (wazero)
         SQLite preview.db + disposable test databases
         OR: native candidate platform backend
```

| **Component** | **Responsibility and local implementation** |
| --- | --- |
| Builder UI | Projects, AI conversation, activity, live preview, test results, Git diff, approve/rollback. CLI-first in v0.1; GUI D1-D4 lands in v0.2. |
| Supervisor | Stable native Go process, local management API, lifecycle, state reconciliation and promotion. |
| Sandbox | Docker workspace per active project; fixed image with Go, Node, OpenCode, Playwright and CLI; no host Docker socket. |
| Guest execution | WASI Preview 1 command module, fresh instance per HTTP request, cached compiled modules, controlled host functions. |
| Platform services | Database, logs and minimal request handling. Local filesystem storage as needed. Service interfaces allow later RPC. |
| Data | Separate SQLite metadata and project DB files; migration adapter, consistent snapshots and isolated test copies. |

A preview endpoint exposes only the running draft application, never its terminal, OpenCode management interface or supervisor. A project workspace can be stopped without deleting its saved source or session state. Keep the active working version and candidate at separate addresses and in separate directories and data roots.

### Build-tag split (summary)

Both identity and snapshots swap at compile time via `-tags local`, never via guest input or runtime config in v0.1. Default build (no tags) fails closed.

- Identity (`internal/identity/`): `local` = fixed super-admin for superlocal dev only; default = scoped-from-config and refuses fixed (`identity_mode:fixed` must refuse to start).
- Snapshots (`internal/snapshots/`): `local` = safe file API (Backup API or VACUUM INTO); `!local` = Turso download, v0.1 stub returns NOT_SUPPORTED.
- CLI calls the `Snapshooter` interface and `Provider` interface, never branches on tags. Makefile/CI run both matrices (`build-local`/`build`, `test-local`/`test`).
- Full verbatim contract lives in 02 §6 and 03 §B2.

## 5. Project model and artifact lifecycle

Each customer project is a private monorepo. The same pattern applies to the platform repository, with trusted native components distinguished from untrusted generated components.

```
project/
  AGENTS.md         # project guidance, not security policy
  platform.json     # project kind, SDK/ABI, routes, commands
  ui/               # React + TypeScript; package lockfile
  api/              # Go source; go.mod and go.sum
  agents/           # future Flowise JSON definitions
  database/         # migrations, schema, synthetic seeds
  tests/            # API, UI, regression and agent tests
  openapi/          # public API contract when needed
```

| **Resource** | **Source of truth** |
| --- | --- |
| Source, migrations, tests and dependency locks | Git; main is last promoted source; draft branch per session |
| Runtime binaries and UI assets | Content-addressed artifact directory (later object storage) |
| Project and workspace metadata | Supervisor SQLite, distinct from all app databases |
| Preview and test database state | Separate local DB files; consistent snapshots; never commit live DBs |
| AI session and logs | Protected workspace state / event journal; bounded retention |
| Credentials | Supervisor-owned config or scoped provider credentials; never Git or guest Wasm |

### Development workflow

1. Open a project and restore its draft branch and saved workspace state. Create a fresh DB from migrations and seeds, or restore a permitted snapshot.
2. Start preview UI and API; attach OpenCode to the workspace. Stream normalized activity to the builder (CLI-driven in v0.1; SSE GUI in v0.2). Let the AI edit, compile, migrate, test and inspect logs/browser behavior.
3. For each completed change, save a checkpoint commit. Run regression tests against a fresh test database, independent of the live preview DB.
4. Build immutable candidate artifacts, record commit/hash/schema and toolchain versions; run independent validation outside the editable workspace (CLI `build`/`validate` in v0.1; independent gate E3 in v0.2).
5. Developer reviews diff and test evidence, explicitly approves activation (CLI approval in v0.1; GUI promotion gate in v0.2). Retain the previous release and a database recovery point. Do not replace live production data with a test copy.

### Self-development safety

The stable supervisor builds a candidate of the platform in a different workspace and port namespace. The candidate uses a separate metadata DB initialized from a safe snapshot or seed. Promotion is an operator-controlled switch; keep a known-good supervisor binary or image and a recovery CLI that does not depend on the builder UI. In v0.1 the candidate preview is CLI-driven (E1-E2); the atomic gate/switch/rollback (E3-E5) is v0.2.

## 6. Future hosting architecture

After local dogfooding, extend adapters rather than rewrite the application programming model. The following is a target, not a deployment requirement for the first release.

| **Layer** | **Local** | **Future hosted** |
| --- | --- | --- |
| Gateway | Local Go HTTP server | Go gateway + Traefik/Caddy; wildcard TLS |
| Development | Docker workspace | On-demand hardened Linode sandbox; prebuilt image, idle cleanup |
| Execution | Local wazero worker | Independent warm Wasm worker pool; cache by artifact hash |
| UI | Vite preview / static dist | Object storage / CDN; tenant host routing |
| Application DB | SQLite | Turso database per app; dev branches and local snapshots |
| Platform metadata | SQLite | Managed PostgreSQL when justified |
| Customer agents | Not needed for first release | Flowise JSON registered once per version; persistent sessions and SSE |
| Queue | In-process bounded jobs | Flowise queue mode with BullMQ + Redis/Valkey as needed |
| Deployment | Local Docker/native services | Start with minimal VMs; LKE only when needed |

For hosted customer agents, Flowise is a separate execution service, not the coding agent. OpenCode develops projects; Flowise executes published customer workflows. A future trusted adapter maps app agent IDs and conversation IDs to registered Flowise definitions. Validate allowed node types and integrations before accepting definitions; no arbitrary JS in shared workers.

## 7. Major risks and design gates

| **Risk** | **Required response** |
| --- | --- |
| AI breaks its own platform | Stable/candidate isolation, external validation and manual promote/rollback |
| Untrusted generated code or build commands | Resource limits, restricted capabilities, scoped filesystem/network, no privileged mounts; hardened isolation before public hosting |
| Database rollback destroys new writes | Local snapshot resets only for dev/test; production data-preserving migrations and recovery plan |
| Runtime lock-in or cold-start overhead | Pin toolchains, compile/cache artifacts, benchmark Go modules; stable SDK/ABI |
| Scope creep | First release is self-development, not public SaaS; only add capabilities required by a working milestone |

Slip note (v0.2): D (GUI D1-D4) + E3-E5 (gate/promotion/recovery) slipped from v0.1 to v0.2 behind an architecture checkpoint after E1-E2 CLI validation. superlocal.docker.compose is scoped for v0.2, not v0.1.

## 8. Reference documentation

- Go WASI and host imports: [https://go.dev/blog/wasi](https://go.dev/blog/wasi)
- wazero runtime: [https://wazero.io/docs/](https://wazero.io/docs/)
- OpenCode API: [https://opencode.ai/docs/api](https://opencode.ai/docs/api)
- Playwright MCP: [https://github.com/microsoft/playwright-mcp](https://github.com/microsoft/playwright-mcp)
- Turso branching: [https://docs.turso.tech/features/branching](https://docs.turso.tech/features/branching)
- Flowise prediction: [https://docs.flowiseai.com/using-flowise/prediction](https://docs.flowiseai.com/using-flowise/prediction)

Companion documents: 02 SDK and host-runtime specification; 03 local development implementation plan.
