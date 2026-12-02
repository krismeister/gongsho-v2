# Agent sandboxing — future requirements

Status: proposed, not built. Companion to `roadmap.md` (hard sandboxing
arrives with console mediation) and `agent-workflow-usecase-1.md`
(convention plus prompt scoping in v1).

## Goal

An AI that edits code sees exactly one codebase. It can read and write
that deployment dir. Everything else is read-only or denied.

## Definitions

- Editor: a worker (`api-dev`, `ui-dev`) that changes app code.
- Planner: owns project state, frames tasks, orders teardown. Not sandboxed
  the same way; it coordinates across deployments in one project.
- Codebase: one deployment dir,
  `apps/<team>/<project>/<deployment>/` under `GONGSHO_HOME`.
- Platform: `templates/`, `tools/`, `proxy/` main files, ID rules, specs.

Lane rule stays: building an app goes to the planner; changing the
platform goes to the system editor. See `docs/skills.md`.

## Filesystem

- Writable: the assigned deployment dir only, including its generated
  outputs (`gen/`, `src/client`).
- Read-only: the contracts the editor needs (`docs/ai/contracts/`),
  the assigned template README, explicitly passed inputs (below).
- Denied for write: `templates/`, `tools/`, `proxy/`, `bin/`, `run/`
  outside the session, all other `apps/` trees.
- Denied for direct write: `data/<id>/app.db` (harness-managed, via
  `migrate` and `deploy` only), `.env` machine file, secrets values.
- Denied for read: machine `.env` secrets, other scopes' keys, other
  projects' code unless passed as an input.

## Explicit inputs

Cross-deployment reads happen only through planner-passed inputs:

- UI editors consume API specs only as pinned snapshots refreshed by
  `refresh-spec`. No live tree reads across deployments.
- Cross-worker checks use planner-passed dev addresses (for example
  `http://localhost:8181/dev/<session>/<path>/`). Stable is never
  touched by development work.
- Session scratch (`run/<session>/`, dev sockets
  `proxy/sockets/*.dev-<session>.sock`, routes
  `proxy/dev.d/<session>-*`) is the only shared runtime surface.

## Execution

- Editors invoke platform changes only through `tools/*` verbs (later:
  console orchestration endpoints). No direct Caddy reloads, proxy
  renders, pin edits, or SQL against `data/`.
- Secrets stay blind: metadata-only reads, injection at start, rotation
  on restart. Builds stay secret-free.
- Machine ports stay fixed: `:8181` plus `127.0.0.1:2019` for the
  regular runner; scratch uses `8281` plus `127.0.0.1:2020`. See
  `docs/ai/contracts/e2e-standard.md`.
- Long-lived processes start detached from a real terminal, never from
  an agent shell call. See `docs/ai/runbook.md`.

## Runner mapping (opencode)

The requirements above are runner-neutral. The preferred runner is
opencode: one private server per editor (`--standalone`), rooted at a
scratch checkout in its own parent dir, with a project config that
allows the assigned deployment dir and denies the platform trees.
Planner sessions map to opencode sessions (`--session`, `--continue`).

## Verification

- Positive: an editor completes its task (schema, gen, service,
  migrations; or snapshots, clients, screens) using only allowed paths
  and verbs, verified through Caddy.
- Negative: writes outside the assigned dir fail; proxy, tools,
  templates, other apps, direct DB writes fail; `.env` value reads fail.
- Each negative case keeps one reproducible probe. The repo's harness
  suites (`tools/tests/run.sh`, `check`/`e2e`, `template-check`) stay
  green unmodified.

## Non-goals

- No org layer, no deployment versioning, no multi-instance APIs.
- No queue broker choice here; cross-project traffic already commits to
  the queue rule in `roadmap.md`.
- No platform edits by editors, even when the fix looks small.

## Open questions

- Sandbox unit: deployment dir (recommended) versus whole project.
- Read-only template access: full README versus minimal excerpt.
- Enforcement point: OS user plus mounts (recommended) versus
  runner permissions alone.
- Promotion path from isolated scratch areas to stable.

## Deferred

- Orphan handling for anything created outside the mediated path.
- Sweep verb for dead sessions. Manual cleanup until then.
- Zero-downtime deploy handoff, TLS, custom domains.
