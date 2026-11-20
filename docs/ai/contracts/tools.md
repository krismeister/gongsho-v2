# Tools

One `.sh` verb per file plus shared `lib.sh` (assumed). Conventions for every
verb: strict mode, `--help`, explicit args, exit 0 success / 1 operational
failure with a message / 2 usage error, temp-then-rename for all writes,
`[verb]` log prefix. YAML reads go through `yq` (documented prerequisite
alongside Go, Node, Caddy).

## Project-lane verbs (human now, agents later)

- `create <path> --template <name>` — validate ID, scaffold app, write pin,
  create empty DB plus migrate to latest, render proxy file, reload Caddy.
  Verb name `create` assumed.
- `build <id>` — app source to mirrored `bin/` output (atomic promotion via
  `.new` plus rename). API output is a single binary at `bin/<id>/api`
  (assumed name); UI output is the static bundle only — `bin/` never holds
  anything else. UI builds regen Hey API clients from snapshots first, but
  only after the freshness check passes, so regen input is pinned and the
  write is normally a no-op; unexpected diffs surface in git status. Never
  touches proxy, DBs, or processes. `--if-stale` exits 0 without building
  when the output is newer than every source.
- `deploy <id>` — build, ensure proxy file (re-render from template
  plus pin), reload, migrate plus restart
  (APIs) or bundle swap (UIs), verify through Caddy. Restores DB backup and
  aborts loudly on failure.
- `retire <id>` — stop, remove proxy file plus reload, archive the app dir
  plus its `data/` dir (in v1, assumed; archive alongside, never auto-delete).
- `start|stop|restart|status <id>` — pidfile supervision; status covers
  process state plus endpoint health.
- `dev-up <session> <id>...` — dev copies for a session: ensure stable
  stanzas, then sockets, scratch DBs, `/dev/` routes (routes only; e2e
  builds its bundle first — assumed).
- `dev-down <session>` — kill copies, remove routes plus reload, delete
  scratch. Manual cleanup for orphans; no sweep verb in v1.
- `check <id>` — direct-socket API checks plus UI bundle checks. No browser.
- `e2e <id>...` — hermetic browser run per the e2e standard.
- `refresh-spec <ui-id> <api-id>` — explicit snapshot copy. Never automatic.
- `migrate <id>` — backup (stable only), migrate up, verify version. Read by
  deploy and dev flows; runnable standalone for inspection. Prefers a
  prebuilt `tools/bin/migrate` matching the pin, else `go run`.
- `cache-warm` — download template Go modules, compile the pinned
  migrate binary into `tools/bin/` (plus version sidecar), compile the
  in-repo `secretsread` helper into `tools/bin/` (plus source-hash
  sidecar), compile the pinned lefthook binary into `tools/bin/` (plus
  version sidecar) and install its hooks, compile the pinned goa CLI
  for build-cache warmth, vendor the pinned pnpm into `.cache/pnpm`
  (plus sidecar) with UI deps prefetched. Idempotent.
- `fmt` — format repo Go sources in place (`gofmt -w`), report changed
  files. Never touches apps/, `.git`, or `.cache`. Idempotent.
- `install <id>` — install a UI deployment's node deps via vendored
  pnpm (shared store). APIs have nothing to install.
- `pnpm <args...>` — vendored pnpm with the shared store
  preconfigured (store commands); run/exec pass through.
- `startup` — ensure Caddy, run `cache-warm`, re-render all proxy
  stanzas plus one reload, boot every deployment
  (APIs first): build when stale, start APIs unless running, verify
  all through Caddy. Idempotent; collects per-deployment failures.

### Versioning-ledger completion hook

Env-gated on `LEDGER_API_URL` (unset or empty by default). When set to
the full phase-complete (or close) endpoint for the phase being executed,
the phase-execution verbs — `build`, `deploy`, `e2e` only — POST
`{"commit":"<sha>"}` to it on success, where `<sha>` is the deployment
repo's HEAD (`git rev-parse HEAD` in the app dir, `unknown` when the app
dir is not a git repo). When unset or empty: zero calls, zero behavior
change (the hook returns before curl, with no log output). A failed
notification (unreachable API, missing curl) is logged but never fails
the verb. No other verb notifies. The `create` verb git-inits each new
deployment repo (plus a scaffold commit), so later work follows
e2e-green-then-commit-then-POST-sha; `retire` archives the app dir with
its `.git` history intact.

## System-lane verbs (human-driven)

- `template-check <template>` — scaffold a scratch app, build, check, tear
  down. Required by the exit gate.
- `setup` — first-run machine provisioning: prerequisite check, machine
  `.env` ensure, master-key ensure; then hand off to `cache-warm` /
  `startup`. Idempotent.
- `template-new` skipped for v1 (assumed); version bumps ride the later
  upgrade mechanism.

## `lib.sh` (sourced, never run)

Thin wrapper: globals, frozen constants, and `VERB` default, then sources
every module in `lib/`. Verbs source `tools/lib.sh` only, never modules
directly. Two roots: `REPO_ROOT` (the checkout; `GONGSHO_REPO` overrides
detection) for `bin/`, `run/`, `proxy/`, `templates/`, `tools/`, and
`GONGSHO_HOME` (default: parent of the checkout; machine config wins) for
`apps/` and `data/`. One concern per module file:

- `log.sh` — `log`/`err`/`die`/`usage`, exit 1/2 discipline.
- `ids.sh` — ID/path/session validation and ID↔path derivation.
- `paths.sh` — tree/socket/pidfile/proxy/data-root path builders.
- `pin.sh` — YAML reads via mikefarah `yq` (flavor-guarded), pin
  validation, template kind.
- `io.sh` — dir ensure, atomic temp-then-rename writes, time, session
  minting, hashing, Go-cache fallback plus `GOFLAGS` handling (see
  `../planning/environments.md`).
- `caddy.sh` — Caddy reload.
- `health.sh` — direct-socket and TCP getters, JSON comparison,
  polled health wait.
- `proc.sh` — pidfile reads, liveness, supervised stop.
- `render.sh` — stable stanza render plus `ensure_proxy_file`
  (re-render from template plus pin), asserted dev-stanza
  derivation, `gen-config.json` writer.
- `env.sh` — `.env` ensure plus source, pin-derived injected exports,
  `secretsread` lookup (prebuilt-or-`go run`) plus its source-hash,
  master-key ensure.
- `tpl-*.sh` — one driver per template (same function interface:
  install need, scaffold, build, e2e runner, regen check, cache
  warm); `tpl.sh` dispatches by template name. Verbs branch on
  `api|ui` kind and delegate template differences here, so a new
  template adds a driver plus dispatcher arms instead of
  re-editing every verb.

## `tests/` (committed, hermetic)

`tools/tests/run.sh` runs every suite with a combined pass/fail
summary and exits nonzero on any failure. Suites derive the repo root
from their own location, build all fixtures at runtime under `mktemp`
scratch (trap-cleaned), and work against fake roots only — one scratch
dir serves as both `GONGSHO_HOME` and `GONGSHO_REPO`, so the real home
trees (`apps/`, `data/`) and repo trees (`bin/`, `proxy/`, `run/`,
`tools/`) are never written. Static fixtures live under
`tools/tests/fixtures/`. Every verb carries positive plus key failure
cases here; `lib.sh` changes must keep the suite green unmodified
unless the change itself is the contract.
