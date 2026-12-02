# SDK & host-runtime specification

*AI application platform | Proposed Go SDK v0.1 and host ABI v1*

*Version 0.2 • Engineering specification • 2 December 2026*

## Decision log (v0.2 — 2 Dec 2026)

- Reset to clean tree; prior harness on branch archive/harness-20261202, tag harness-final. Live sources remain in sibling ../apps, DBs in ../data.
- v0.1 rescoped CLI-first: A+B+C+E1-E2. D (GUI D1-D4) + E3-E5 (gate/promotion/recovery) move to v0.2 behind an architecture checkpoint. superlocal.docker.compose noted for v0.2.
- Module: github.com/krismeister/gongsho-v2. OpenCode pinned v2.4.3 (vendored OpenAPI at C-start).
- SQL v0.1: trusted-projects-only (hole documented). Snapshots via Backup API or VACUUM INTO; raw cp of live WAL forbidden.
- Identity + snapshots swap at compile time (-tags local vs default, fail closed). P1/P2 frozen as DRAFT until E passes.
- docs/ is current truth, rewritten in place; superseded versions frozen in docs/_archive/.

## 1. Purpose and scope

The SDK is the programming contract for AI-generated Go applications. It provides familiar Go libraries while keeping infrastructure authority in a trusted host. The host may implement capabilities locally or delegate to shared backend services. A future change from SQLite to Turso, or local files to S3, should not change application source code.

The API names and ABI below are the platform's proposed contract, not APIs supplied by wazero, OpenCode or Flowise. The first release implements only P0 operations; P1 and P2 are specified extension contracts, not required for dogfooding.

Module: `github.com/krismeister/gongsho-v2`. SDK import path: `github.com/krismeister/gongsho-v2/sdk/go/...` (packages `app`, `db`, `identity`, `log` at P0). Toolchain versions (Go, wazero, SDK) are recorded at A1, not invented here; do not hard-code version numbers in this spec.

| **Package** | **Responsibility** | **Delivery** |
| --- | --- | --- |
| app | HTTP request adapter and response helpers | P0 |
| db | Queries, writes, atomic batches | P0 |
| log | Structured diagnostic events | P0 |
| identity | Read-only execution/user identity | P0 fixed local identity (build-tag split; see §6) |
| storage | App-scoped objects | P1; local only if needed early |
| httpclient | Governed outbound requests | P1 |
| agents | Invoke/resume customer Flowise workflows | P1 |
| auth | Authorization helpers, backed by trusted identity | P2 |
| secrets | Credential references; never expose raw values | P2 |
| cache, events, jobs | Shared cache, events and durable jobs | P2 |

P0 is intentionally small: app, db, log and identity metadata. Project creation, VM provisioning, migrations, DB cloning, release activation and sandbox control are **management-plane operations** outside the guest SDK.

## 2. Runtime and build model

Use the standard Go toolchain targeting WASI Preview 1. Start with command modules, not WASI HTTP components or long-lived server sockets. The trusted gateway invokes one module per HTTP request, supplies request data over stdin, and reads one bounded response envelope from stdout. stderr is for bounded diagnostics. The guest has no listener or direct host network access. Cache compiled modules, not guest memory; instantiate a fresh guest for each invocation. Native Go unit tests use an injected mock transport or native test adapter. Test the real Wasm binary too.

```
GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 \
  go build -trimpath -o dist/api.wasm ./cmd/api
```

Pin the Go, wazero and SDK versions in the build manifest and dependency lockfiles. Compatibility with guest imports, native test stubs, timeouts and memory limits is a mandatory early proof of concept. Do not promise a cold-start target before measuring representative artifacts.

## 3. HTTP application API (P0)

The SDK exposes the standard Go net/http handler interface. app.Run reads exactly one JSON request envelope, constructs an http.Request, calls the handler with an in-memory response writer, then emits the response envelope. The guest does not use http.ListenAndServe. Standard middleware and http.ServeMux are supported if they do not require unsupported interfaces such as connection hijacking or streaming flush.

```
// package app
func Run(h http.Handler) error
func JSON(w http.ResponseWriter, status int, v any) error
func Fail(w http.ResponseWriter, status int, code, message string)

// cmd/api/main.go
func main() {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /api/products", listProducts)
    if err := app.Run(mux); err != nil { os.Exit(1) }
}
```

The SDK may use context.Context for native callers and guest code. The host enforces its own deadlines regardless of guest-provided context. Incoming headers are filtered; hop-by-hop headers and internal credentials are removed. The host derives routing and identity from trusted metadata, not guest-supplied IDs. The guest response may not set platform authentication cookies or hop-by-hop headers. Errors are returned as bounded JSON; a panic, invalid envelope or trap yields a sanitized gateway error, not a raw stack trace.

### Invocation envelope (JSON, UTF-8)

The following fields are required unless explicitly optional. Body bytes are base64, headers map to arrays of strings, and path includes no scheme or authority. Preserve the query string independently. The host supplies a unique request ID for correlation.

```
{"method":"GET","path":"/api/products","query":"limit=10",
 "headers":{"Accept":["application/json"]},"body_b64":"",
 "request_id":"req_01","deadline_unix_ms":1796150000000}
{"status":200,"headers":{"Content-Type":["application/json"]},
 "body_b64":"W10="}
```

status is 200–599 (no interim responses). The body above decodes to []. The host may reject oversized bodies or invalid headers; the guest must not emit other stdout text. SDK log calls or stderr carry diagnostics. Guest SSE, WebSockets, multipart streaming and file streaming are intentionally deferred. Builder/OpenCode SSE runs in the native control plane, independent of this guest protocol.

## 4. Versioned host ABI and transport (P0)

Choose a small, stable JSON RPC ABI instead of embedding infrastructure logic in every module. Standard Go's //go:wasmimport directive can declare imported Wasm functions; guest wrappers marshal values and call the host. In native tests, a build-tagged Go implementation invokes a fake transport. Only the WASI target imports the following functions from module platform_v1.

| **Imported function (Wasm32)** | **Contract** |
| --- | --- |
| call(req_ptr:i32, req_len:i32) -> i32 | Copy/validate request; dispatch once; return nonzero invocation-local response handle. Zero means fatal transport failure. |
| response_len(handle:i32) -> i32 | Return exact positive response byte length; zero for invalid handle. |
| response_read(handle:i32, dst_ptr:i32, cap:i32) -> i32 | Copy full stored response if capacity is sufficient; return bytes written, or zero on failure. Never re-execute operation. |
| response_drop(handle:i32) | Release buffer; idempotent. Host also releases all handles at invocation end. |

Guest wrappers must keep Go backing buffers alive until a host call returns; copy data into guest-owned memory, validate returned lengths, and always drop handles. Host validates pointer + length without overflow, checks memory ranges, copies inputs before asynchronous work, enforces per-invocation buffer limits, and never retains guest memory views. Use invocation-specific handle tables, not global handles. Unknown import namespaces fail instantiation. Unknown operations return NOT_SUPPORTED.

### RPC request and response

```
{"op":"db.query","args":{"sql":"SELECT id FROM products",
 "params":[]},"timeout_ms":2000}
{"ok":true,"result":{"columns":["id"],
 "rows":[[{"t":"i64","v":"1"}]]}}
{"ok":false,"error":{"code":"BUSY","message":"Database busy",
 "retryable":true,"request_id":"req_01"}}
```

The request never accepts tenant ID, app ID, DB filename, raw credentials or arbitrary service URL for privileged operations. The host injects a trusted execution scope: project/app ID, environment, release ID, invocation ID, user identity, capabilities and deadline. Optional timeout may shorten, never extend, the host deadline. The host adapter may later translate the request into internal HTTP/gRPC with a signed scoped identity.

SDK common type: type Error struct { Code string; Message string; Retryable bool; RequestID string } implements error; use typed errors rather than matching messages. No retry of a potentially committed mutation without an idempotency contract. ABI additions must be backward compatible; breaking changes use a new namespace such as platform_v2.

## 5. Database contract (P0)

v0.1 posture — trusted projects only. Until SQLite authorizer/parser enforcement lands, the local dev runtime is limited to trusted projects. This hole is documented here and must be closed before untrusted tenants.

One database per application and environment. The host, not the guest, chooses the database. SQLite locally; a future Turso adapter must pass the same contract tests. The local service keeps a single writer connection per active database and a bounded reader pool where appropriate. WAL mode permits concurrent reads with serialized writes; use short transactions, busy deadlines and parameter binding. Do not share live WAL files across machines. Raw cp of a live WAL database is forbidden — use SQLite Backup API or VACUUM INTO (see snapshot seam below).

```
// package db (illustrative public signatures)
func Query(ctx context.Context, sql string, args ...any) (Rows, error)
func Exec(ctx context.Context, sql string, args ...any) (Result, error)
func Batch(ctx context.Context, statements []Statement) ([]Result, error)
type Statement struct { SQL string; Args []any }
type Rows struct { Columns []string; Values [][]Value }
type Result struct { RowsAffected int64; LastInsertID *int64 }
type Value struct { Type string; Value any }
```

| **Operation** | **RPC arguments/result and behavior** |
| --- | --- |
| db.query | sql, params -> columns, rows. Exactly one read-only statement; bounded materialized result. Reject overflow, never silently truncate. |
| db.exec | sql, params -> rows_affected, last_insert_id. One authorized DML statement, committed before success. Insert ID nullable. Use decimal strings for 64-bit result integers on wire. |
| db.batch | statements array of {sql,params} -> ordered results. One host-owned atomic write transaction; rollback all if any fails. No interactive transactions across RPCs. |

### Data representation and SQL policy

Tagged wire values preserve SQLite types: {"t":"null"}, {"t":"i64","v":"9223372036854775807"}, {"t":"f64","v":3.5}, {"t":"text","v":"abc"}, {"t":"blob","v":"AQI="}. Accept nil, bool (mapped to 0/1), integer types within signed 64-bit range, finite floats, string, and []byte; reject unsupported types. Encode blobs base64; preserve column order and duplicate names by returning row arrays. SDK convenience scanners can be added without ABI changes. Never interpolate parameters.

Runtime SQL may access only the application's data. Reject ATTACH/DETACH, extension loading, transaction control, file access, schema changes and unsafe PRAGMAs using a robust SQLite authorizer/parser or a constrained operation layer; simple string prefix checks are insufficient. Use your existing migration engine under the supervisor for DDL. For P0, use a SQLite driver that supports the required enforcement or limit the local dev runtime to trusted projects until that enforcement is implemented. Enforce separate query/write permissions and limits on statements, rows, bytes, and duration.

Batch does not support branching on prior statement results. Use conditional SQL and database constraints for concurrency-sensitive invariants; add a more expressive bounded transaction protocol only if a demonstrated use case requires it.

### Snapshot seam (§5.x — build-selected)

CLI snapshot/restore goes through a `Snapshooter` interface, never raw file copies:

```
// internal/snapshots (no tag)
type Snapshooter interface {
  Snapshot(ctx context.Context, dbPath, destPath string) error
  Restore(ctx context.Context, snapPath, dbPath string) error
}
```

- `file.go` (`//go:build local`): safe file API — MUST use SQLite Backup API or VACUUM INTO. Raw cp of live WAL forbidden.
- `turso.go` (`//go:build !local`): versioned DB via Turso, download to destPath. v0.1: stub returns NOT_SUPPORTED; full wiring is the second slice of B2.
- CLI calls the interface, never branches on tags. See full tag-split contract in §6 and 03 §B2.

## 6. Identity, logging and error semantics (P0)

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

```
// package identity
func Current(ctx context.Context) (Identity, error)
type Identity struct {
    ProjectID, Environment, ReleaseID, RequestID, UserID string
}
// package log
func Info(ctx context.Context, msg string, fields map[string]any)
func Warn(ctx context.Context, msg string, fields map[string]any)
func Error(ctx context.Context, msg string, fields map[string]any)
```

identity.current returns public scope fields (snake_case JSON). log.write accepts level, message, fields; host adds timestamp/scope, redacts sensitive data and enforces quotas. Logging is best-effort and non-recursive; never expose raw secrets or stack traces to browsers.

| **Error code** | **Semantics / gateway mapping when uncaught** |
| --- | --- |
| INVALID_ARGUMENT | Malformed input or unsupported parameter; 400 |
| DENIED | Missing capability or forbidden operation; 403 |
| NOT_FOUND | Scoped resource absent; 404 |
| CONFLICT | Constraint / version conflict; 409 |
| LIMIT_EXCEEDED | Size/quota/concurrency limit; 413 or 429 as appropriate |
| BUSY | Temporary DB/worker contention; 503 |
| TIMEOUT | Deadline reached; 504 |
| NOT_SUPPORTED | Operation not implemented in this host; 501 |
| INTERNAL | Unexpected host/guest failure; 500, sanitized |

retryable is not a guarantee that repeating side effects is safe. Retry only reads or explicitly idempotent writes within the deadline; distinguish rollback from ambiguous commit. Guests may map business errors to HTTP status. Preserve a correlation ID.

## 7. Initial runtime budgets

| **Limit** | **Proposed local starting value** |
| --- | --- |
| Wall deadline / individual DB operation | 5 s / 2 s, capped by remaining invocation time |
| Guest linear memory | 128 MiB (2,048 Wasm pages); validate with real Go builds |
| Request and response body | 1 MiB each; 2 MiB encoded envelope cap |
| RPC payload/response | 1 MiB each; max 16 live response handles, 4 MiB aggregate |
| DB result / batch | 1,000 rows and 1 MiB serialized cap / 32 statements |
| Worker concurrency / backlog | 4 active invocations per worker / 32 queued; configurable |

Provisional limits: also bound host CPU, RSS, disk, logs and cache. Enable wazero cancellation and host call deadlines; deny filesystem preopens and environment secrets.

## 8. Storage and outbound integrations (P1)

> DRAFT — reference only until E passes. Do not build to this in v0.1.

Implement only as use cases emerge. The SDK exposes the same operation names in local and hosted modes, but all resource resolution occurs in the host. The following public contracts are proposed and must be versioned before implementation.

```
// package storage
func Get(ctx context.Context, key string) (Object, error)
func Put(ctx context.Context, key string, data []byte,
    contentType string) (ObjectMeta, error)
func Delete(ctx context.Context, key string) error
func List(ctx context.Context, prefix, cursor string,
    limit int) (Page, error)
// package httpclient
func Do(ctx context.Context, req Request) (Response, error)
```

| **Operation** | **RPC arguments / result** |
| --- | --- |
| storage.get | key -> data_b64, meta |
| storage.put | key, data_b64, content_type -> meta |
| storage.delete | key -> empty object; idempotent delete |
| storage.list | prefix, cursor, limit -> items, next_cursor |
| httpclient.do | integration, method, path, query, headers, body_b64, optional idempotency_key -> status, filtered headers, body_b64 |

Object = bytes + ObjectMeta; ObjectMeta = key, content type, size, etag, updated time; Page = metadata list + opaque cursor. Keys are app-relative logical names, not host paths. Reject absolute paths, .., symlink escapes and invalid encodings. Write via atomic temp file replacement locally. Future adapter uses scoped object-storage prefixes. Object size is limited by RPC budgets; add explicit chunked transfers later.

Request uses an integration alias, not arbitrary authority; Response is buffered status, headers and bytes. The host stores integration configuration and credentials, validates allowed methods and path patterns, injects credentials, applies DNS/IP/redirect checks and denies private/metadata endpoints unless explicitly approved. Mock integrations by default in development. No credential values may pass back to guest code. Apply response limits, rate limits, timeouts and redaction. External writes are never blindly retried; support an idempotency key only when the provider supports it.

### Adapter contracts (trusted host)

Implement DBProvider, ObjectStore, IntegrationClient, IdentityProvider, AgentProvider, LogSink as narrow Go interfaces, with context-aware methods mirroring operations above. Local adapters receive the already validated ExecutionScope. Cloud adapters are separately configured; a guest never chooses its backend. Inject providers at process startup, not from the application manifest.

## 9. Customer agent integration (P1)

> DRAFT — reference only until E passes. Do not build to this in v0.1.

Flowise is a future adapter. It is not required for the first self-hosting release. Register a validated agent definition once per published version; store the mapping (app, release, agent alias) -> flow ID. The trusted platform service owns Flowise authentication, session mapping and conversation access. OpenCode's coding sessions remain separate.

```
// package agents
func Invoke(ctx context.Context, req InvokeRequest) (Reply, error)
func Resume(ctx context.Context, req ResumeRequest) (Reply, error)
```

| **Operation** | **RPC arguments / result** |
| --- | --- |
| agents.invoke | agent, conversation_id (optional), message, variables (allowlisted) -> conversation_id, message_id, text, data, status, optional approval_id |
| agents.resume | conversation_id, approval_id, decision, feedback -> same reply shape; verifies pending action and approved payload |

Conversation IDs are opaque platform identifiers; the host validates project and user ownership. Serialize concurrent turns for the same conversation and pin its agent version. A new conversation ID may be generated by the host. Expose only allowed override fields. Use Flowise prediction API and persistent memory configured per workflow. Human approvals must bind to the exact intended action; test agents use mock email/payment/order integrations.

Synchronous guest Invoke is suitable only for bounded calls that fit the deadline. For long-running agents, use a native gateway endpoint returning SSE or a durable run ID (P2). Do not hold a guest instance or DB transaction while waiting for human approval. Native gateway streaming can proxy validated Flowise SSE events and normalize them; no raw internal tool events or credentials are exposed. Flowise licensing, tenant isolation, executable-code nodes, capacity and queue mode must be evaluated before customer hosting.

## 10. Additional capability contracts (P2)

> DRAFT — reference only until E passes. Do not build to this in v0.1.

| **Package / SDK signatures (proposed)** | **Host semantics** |
| --- | --- |
| auth.Has(ctx, permission string) (bool,error) | auth.has; evaluates authenticated server-side grants, not caller claims. |
| secrets.Exists(ctx, alias string) (bool,error) | secrets.exists; checks scoped alias availability; actual credential injection remains inside host integrations. No Get returning raw secrets. |
| cache.Get(ctx,key) ([]byte,bool,error); Set(ctx,key,value,ttl); Delete(ctx,key) | cache.get/set/delete; tenant namespace, bounded TTL/value, best-effort data not source of truth. |
| events.Publish(ctx, name string, payload json.RawMessage, key string) (string,error) | events.publish; versioned named events; returns event ID; at-least-once delivery, idempotent handlers. |
| jobs.Enqueue(ctx, name string, payload json.RawMessage, key string) (string,error); Status(ctx,id) | jobs.enqueue/status; allowlisted jobs, persisted ID/state, dedupe key and cancellation rules. No arbitrary shell or code. |

Future cache, events, jobs wire schemas mirror these arguments with scoped keys, base64 for bytes, TTL in milliseconds and bounded JSON payloads. Their exact schemas, error/retry policies and permission names must be finalized before implementation. Do not silently simulate unsupported production features.

## 11. Manifest, permissions and compatibility

A release manifest is produced by the trusted build pipeline. A project manifest may request capabilities but cannot grant them. The supervisor grants a separate approved policy and resolves all referenced resources.

```
{"project_id":"app_123","kind":"wasm_app","sdk_version":"0.1.0",
 "abi_version":1,"go_target":"wasip1/wasm","commit":"<git-sha>",
 "api":{"artifact":"api.wasm","sha256":"<digest>"},
 "ui":{"artifact":"ui-dist","sha256":"<digest>"},
 "schema_version":3,"capabilities":["db.read","db.write","log.write"]}
```

P0 grants db.read, db.write, log.write, identity.read as needed; future capabilities include storage.read/write, integration-specific calls and agent aliases. Identity comes only from a trusted execution context. Manifest hashes are verified before loading artifacts. Production policy defaults to deny. Local mode may grant a fixed scoped identity without login but must still separate project DBs and block access to supervisor resources.

`identity_mode` and `snapshot_backend` are build-selected, never guest-requestable. Guests cannot request fixed identity or choose a snapshot backend via SDK input, manifest, or RPC args; the supervisor's build tags (`local` vs default) decide. Default build fails closed.

Keep guest SDK thin; compatible host fixes require only redeploying host services. A guest SDK bug, Go vulnerability or changed guest dependency requires rebuilding affected Wasm artifacts. Record SDK, ABI, Go toolchain, runtime version and dependencies for every release. Breaking wire changes introduce another ABI namespace; support old versions during migration. Runtime upgrades invalidate cached native compilation artifacts when incompatible. Store raw Wasm as canonical artifact, not untrusted native compiled cache files.

## 12. Conformance and release gates

- Build a real Go WASI fixture and verify route, JSON response, SQL write/read and logging end to end. Run equivalent native tests with mocks.
- Assert int64/blob/null preservation, argument binding, batch rollback, simultaneous writes, denied cross-project access and disallowed SQL.
- Assert invalid pointers/lengths/handles, duplicate response reads without repeat execution, malformed envelopes, unknown imports/ops and memory/timeout enforcement.
- Run repeated instances, measure cold/warm p50/p95 latency and peak RSS; test cache eviction, worker traps and cleanup. Document measurements instead of claiming a capacity target.
- Verify identical guest artifact runs against two local environment DBs without code changes. Add Turso parity tests before enabling that adapter.
- Test SDK v0.1 binary on every compatible host release; pin toolchains and test upgrades with old artifacts. Native supervisor and guest sandbox remain separate trust domains.

## 13. References

- Go WASI and go:wasmimport: [https://go.dev/blog/wasi](https://go.dev/blog/wasi)
- wazero API and resource configuration: [https://pkg.go.dev/github.com/tetratelabs/wazero](https://pkg.go.dev/github.com/tetratelabs/wazero)
- SQLite backup: [https://sqlite.org/backup.html](https://sqlite.org/backup.html)
- Turso branches: [https://docs.turso.tech/features/branching](https://docs.turso.tech/features/branching)
- Flowise API: [https://docs.flowiseai.com/using-flowise/prediction](https://docs.flowiseai.com/using-flowise/prediction)

See document 03 for the implementation order, milestones and acceptance tests.
