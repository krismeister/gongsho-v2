# Conformance suite (Milestone A spike)

P0 only: real `wasip1` fixture behind wazero, real SQLite, no UI/Docker/OpenCode.

## Layout

- `abi_db_test.go` — handle table (exactly-once, invalid handle, duplicate
  read without re-execution), unknown op → `NOT_SUPPORTED`, oversized →
  `LIMIT_EXCEEDED`; CRUD, batch atomic rollback, cross-project isolation,
  2-writer concurrency, tagged wire values, forbidden-SQL denial.
- `identity_local_test.go` / `identity_default_test.go` — build-tag split:
  `local` resolves fixed super-admin; default refuses fixed and rejects
  empty scope (fail closed).
- `snapshots_local_test.go` / `snapshots_default_test.go` — `local`
  VACUUM INTO snapshot + restore round-trip; default turso stub returns
  `NOT_SUPPORTED`.
- `wasm_test.go` — compiles `cmd/fixture-api` and `cmd/fault-guest` to
  `wasip1` on the fly, runs them through `internal/host.Runner`:
  health envelope, insert→read-back→log, trap/hang/OOM/badptr containment,
  plus `TestMeasurements`.

## Measurements

`TestMeasurements` writes `measurements.json` (cold = fresh runtime +
compile + one call; warm = fresh guest per call on a reused runtime;
`host_peak_rss_kb` = host process VmHWM, not guest RSS). Regenerate:

```
go test ./tests/conformance/ -run TestMeasurements -v
```

No capacity targets are claimed; numbers are observations for sizing later.
