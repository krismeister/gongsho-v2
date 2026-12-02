// Package host is the trusted control-plane runtime (docs/02 §4-§7).
// It owns the DB, the invocation scope, and the platform_v1 handle table.
// v0.1 posture: TRUSTED-PROJECTS-ONLY. There is no SQLite authorizer/parser
// in this slice; guest SQL passes a conservative keyword screen only. The
// full enforcement mechanism is deferred and the hole is documented here
// and in docs/02 §5. Raw cp of a live WAL database is forbidden everywhere;
// snapshots go through internal/snapshots (VACUUM INTO).
package host

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/krismeister/gongsho-v2/sdk/go/abi"
	_ "modernc.org/sqlite"
)

// Scope is the trusted execution scope injected per invocation.
// It never comes from guest input.
type Scope struct {
	ProjectID   string
	Environment string
	ReleaseID   string
	RequestID   string
	UserID      string
}

// LogEntry is one host-recorded diagnostic event.
type LogEntry struct {
	Level  string         `json:"level"`
	Msg    string         `json:"message"`
	Fields map[string]any `json:"fields,omitempty"`
}

// MaxLogEntries bounds the per-invocation log journal.
const MaxLogEntries = 1024

// Host serves one database with one writer and a bounded reader pool.
type Host struct {
	scope Scope
	db    *sql.DB

	writer sync.Mutex // single writer connection discipline

	hmu     sync.Mutex
	handles map[uint32][]byte
	next    uint32
	aggr    int

	lmu  sync.Mutex
	logs []LogEntry
}

// Open creates a Host over dbPath with WAL + busy deadline.
// The caller owns migrations (products table etc.).
func Open(dbPath string, scope Scope) (*Host, error) {
	if scope.ProjectID == "" || scope.Environment == "" {
		return nil, fmt.Errorf("host: empty scope rejected")
	}
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return &Host{scope: scope, db: db, handles: map[uint32][]byte{}}, nil
}

// Close releases the database.
func (h *Host) Close() error { return h.db.Close() }

// DB exposes the handle for migrations/snapshots in tests.
func (h *Host) DB() *sql.DB { return h.db }

// Logs returns a copy of the journal.
func (h *Host) Logs() []LogEntry {
	h.lmu.Lock()
	defer h.lmu.Unlock()
	return append([]LogEntry(nil), h.logs...)
}

func (h *Host) appendLog(level, msg string, fields map[string]any) {
	h.lmu.Lock()
	defer h.lmu.Unlock()
	if len(h.logs) >= MaxLogEntries {
		return
	}
	h.logs = append(h.logs, LogEntry{Level: level, Msg: msg, Fields: fields})
}

// --- handle table: invocation-local, exactly-once dispatch -------------

// Dispatch parses one RPC request, runs it exactly once, and stores the
// marshaled Response under a fresh handle. Zero means transport failure
// (oversized request or handle exhaustion).
func (h *Host) Dispatch(ctx context.Context, req []byte) uint32 {
	if len(req) > abi.MaxRPCBytes {
		return h.storeErr(&abi.Error{Code: abi.CodeLimitExceeded, Message: "request exceeds 1 MiB", Retryable: false})
	}
	var r abi.Request
	if err := json.Unmarshal(req, &r); err != nil {
		return h.storeErr(&abi.Error{Code: abi.CodeInvalidArgument, Message: "bad rpc envelope"})
	}
	if r.TimeoutMs > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(r.TimeoutMs)*time.Millisecond)
		defer cancel()
	}
	res, herr := h.dispatch(ctx, r.Op, r.Args)
	var resp abi.Response
	if herr != nil {
		resp = abi.Response{OK: false, Error: herr}
	} else {
		resp = abi.Response{OK: true, Result: res}
	}
	raw, _ := json.Marshal(resp)
	if len(raw) > abi.MaxRPCBytes {
		raw, _ = json.Marshal(abi.Response{OK: false, Error: &abi.Error{Code: abi.CodeLimitExceeded, Message: "response exceeds 1 MiB"}})
	}
	return h.store(raw)
}

func (h *Host) store(raw []byte) uint32 {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	live := len(h.handles)
	if live >= abi.MaxHandles || h.aggr+len(raw) > abi.MaxHandleAggr {
		return 0
	}
	h.next++
	if h.next == 0 {
		h.next = 1
	}
	h.handles[h.next] = raw
	h.aggr += len(raw)
	return h.next
}

func (h *Host) storeErr(e *abi.Error) uint32 {
	raw, _ := json.Marshal(abi.Response{OK: false, Error: e})
	return h.store(raw)
}

// ResponseLen returns the stored response length, 0 for invalid handles.
func (h *Host) ResponseLen(handle uint32) uint32 {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	return uint32(len(h.handles[handle]))
}

// ResponseRead copies the stored response. It never re-executes the op,
// so duplicate reads are safe and side-effect free.
func (h *Host) ResponseRead(handle uint32) ([]byte, bool) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	b, ok := h.handles[handle]
	if !ok {
		return nil, false
	}
	return append([]byte(nil), b...), true
}

// ResponseDrop releases a handle; idempotent.
func (h *Host) ResponseDrop(handle uint32) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	if b, ok := h.handles[handle]; ok {
		h.aggr -= len(b)
		delete(h.handles, handle)
	}
}

// --- dispatch -----------------------------------------------------------

func (h *Host) dispatch(ctx context.Context, op string, args json.RawMessage) (json.RawMessage, *abi.Error) {
	switch op {
	case "db.query":
		return h.opQuery(ctx, args)
	case "db.exec":
		return h.opExec(ctx, args)
	case "db.batch":
		return h.opBatch(ctx, args)
	case "identity.current":
		return h.opIdentity()
	case "log.write":
		return h.opLog(args)
	default:
		return nil, &abi.Error{Code: abi.CodeNotSupported, Message: "unknown op " + op}
	}
}

func (h *Host) opIdentity() (json.RawMessage, *abi.Error) {
	out, _ := json.Marshal(map[string]string{
		"project_id":  h.scope.ProjectID,
		"environment": h.scope.Environment,
		"release_id":  h.scope.ReleaseID,
		"request_id":  h.scope.RequestID,
		"user_id":     h.scope.UserID,
	})
	return out, nil
}

func (h *Host) opLog(args json.RawMessage) (json.RawMessage, *abi.Error) {
	var a struct {
		Level   string         `json:"level"`
		Message string         `json:"message"`
		Fields  map[string]any `json:"fields"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad log args"}
	}
	if len(a.Message) > 16<<10 {
		return nil, &abi.Error{Code: abi.CodeLimitExceeded, Message: "log message too large"}
	}
	switch a.Level {
	case "info", "warn", "error":
	default:
		a.Level = "info"
	}
	h.appendLog(a.Level, a.Message, a.Fields)
	return json.RawMessage(`{}`), nil
}

// --- SQL ops (trusted-projects-only) ------------------------------------

var writePrefixes = []string{"insert", "update", "delete", "replace", "upsert"}

// denyKeywords is a conservative screen, NOT the enforcement mechanism.
// Full authorizer/parser is deferred; v0.1 runs trusted projects only.
var denyKeywords = []string{
	"attach", "detach", "pragma", "vacuum", "reindex",
	"create ", "drop ", "alter ", ".read", ".write",
	"load_extension", "fts", "rtree",
}

func singleStatement(sqlText string) (string, bool) {
	t := strings.TrimSpace(sqlText)
	t = strings.TrimSuffix(t, ";")
	if t == "" || strings.Contains(t, ";") {
		return "", false
	}
	return t, true
}

func deniedSQL(t string) bool {
	l := strings.ToLower(" " + t + " ")
	for _, k := range denyKeywords {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

func hasPrefixWord(t string, prefixes []string) bool {
	l := strings.ToLower(strings.TrimSpace(t))
	for _, p := range prefixes {
		if strings.HasPrefix(l, p+" ") || l == p {
			return true
		}
	}
	return false
}

type sqlArgs struct {
	SQL    string `json:"sql"`
	Params []any  `json:"params"`
}

func decodeParams(in []any) ([]any, *abi.Error) {
	out := make([]any, 0, len(in))
	for _, p := range in {
		m, ok := p.(map[string]any)
		if !ok {
			return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad param shape"}
		}
		t, _ := m["t"].(string)
		v := m["v"]
		switch t {
		case "null":
			out = append(out, nil)
		case "i64":
			s, _ := v.(string)
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad i64"}
			}
			out = append(out, n)
		case "f64":
			f, ok := v.(float64)
			if !ok {
				return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad f64"}
			}
			out = append(out, f)
		case "text":
			s, _ := v.(string)
			out = append(out, s)
		case "blob":
			s, _ := v.(string)
			b, err := base64.StdEncoding.DecodeString(s)
			if err != nil {
				return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad blob"}
			}
			out = append(out, b)
		default:
			return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "unknown value type"}
		}
	}
	return out, nil
}

func encodeRowValue(v any) map[string]any {
	switch x := v.(type) {
	case nil:
		return map[string]any{"t": "null"}
	case int64:
		return map[string]any{"t": "i64", "v": strconv.FormatInt(x, 10)}
	case int:
		return map[string]any{"t": "i64", "v": strconv.Itoa(x)}
	case float64:
		return map[string]any{"t": "f64", "v": x}
	case bool:
		if x {
			return map[string]any{"t": "i64", "v": "1"}
		}
		return map[string]any{"t": "i64", "v": "0"}
	case string:
		return map[string]any{"t": "text", "v": x}
	case []byte:
		return map[string]any{"t": "blob", "v": base64.StdEncoding.EncodeToString(x)}
	case time.Time:
		return map[string]any{"t": "text", "v": x.Format(time.RFC3339Nano)}
	default:
		return map[string]any{"t": "text", "v": fmt.Sprint(x)}
	}
}

func isBusy(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "locked") || strings.Contains(s, "busy") ||
		strings.Contains(s, "timeout") || strings.Contains(s, "deadlock")
}

func (h *Host) opQuery(ctx context.Context, args json.RawMessage) (json.RawMessage, *abi.Error) {
	var a sqlArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad query args"}
	}
	stmt, ok := singleStatement(a.SQL)
	if !ok || deniedSQL(stmt) {
		return nil, &abi.Error{Code: abi.CodeDenied, Message: "statement not permitted"}
	}
	if !hasPrefixWord(stmt, []string{"select", "with", "values", "explain"}) {
		return nil, &abi.Error{Code: abi.CodeDenied, Message: "query must be read-only"}
	}
	params, herr := decodeParams(a.Params)
	if herr != nil {
		return nil, herr
	}
	rows, err := h.db.QueryContext(ctx, stmt, params...)
	if err != nil {
		if isBusy(err) {
			return nil, &abi.Error{Code: abi.CodeBusy, Message: "database busy", Retryable: true}
		}
		return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "query failed"}
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	out := map[string]any{"columns": cols, "rows": []any{}}
	count := 0
	for rows.Next() {
		if count >= 1000 {
			return nil, &abi.Error{Code: abi.CodeLimitExceeded, Message: "row limit 1000 exceeded"}
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, &abi.Error{Code: abi.CodeInternal, Message: "scan failed"}
		}
		row := make([]any, len(cols))
		for i, v := range vals {
			row[i] = encodeRowValue(v)
		}
		out["rows"] = append(out["rows"].([]any), row)
		count++
	}
	if err := rows.Err(); err != nil {
		return nil, &abi.Error{Code: abi.CodeInternal, Message: "rows error"}
	}
	raw, _ := json.Marshal(out)
	if len(raw) > abi.MaxRPCBytes {
		return nil, &abi.Error{Code: abi.CodeLimitExceeded, Message: "result exceeds 1 MiB"}
	}
	return raw, nil
}

type wireResult struct {
	RowsAffected string  `json:"rows_affected"`
	LastInsertID *string `json:"last_insert_id,omitempty"`
}

func execStmt(q interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, ctx context.Context, stmtText string, params []any) (wireResult, *abi.Error) {
	stmt, ok := singleStatement(stmtText)
	if !ok || deniedSQL(stmt) {
		return wireResult{}, &abi.Error{Code: abi.CodeDenied, Message: "statement not permitted"}
	}
	if !hasPrefixWord(stmt, writePrefixes) {
		return wireResult{}, &abi.Error{Code: abi.CodeDenied, Message: "exec must be DML"}
	}
	res, err := q.ExecContext(ctx, stmt, params...)
	if err != nil {
		if isBusy(err) {
			return wireResult{}, &abi.Error{Code: abi.CodeBusy, Message: "database busy", Retryable: true}
		}
		return wireResult{}, &abi.Error{Code: abi.CodeInvalidArgument, Message: "exec failed"}
	}
	ra, _ := res.RowsAffected()
	w := wireResult{RowsAffected: strconv.FormatInt(ra, 10)}
	if id, err := res.LastInsertId(); err == nil {
		s := strconv.FormatInt(id, 10)
		w.LastInsertID = &s
	}
	return w, nil
}

func (h *Host) opExec(ctx context.Context, args json.RawMessage) (json.RawMessage, *abi.Error) {
	var a sqlArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad exec args"}
	}
	params, herr := decodeParams(a.Params)
	if herr != nil {
		return nil, herr
	}
	h.writer.Lock()
	defer h.writer.Unlock()
	w, herr2 := execStmt(h.db, ctx, a.SQL, params)
	if herr2 != nil {
		return nil, herr2
	}
	raw, _ := json.Marshal(w)
	return raw, nil
}

func (h *Host) opBatch(ctx context.Context, args json.RawMessage) (json.RawMessage, *abi.Error) {
	var a struct {
		Statements []sqlArgs `json:"statements"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &abi.Error{Code: abi.CodeInvalidArgument, Message: "bad batch args"}
	}
	if len(a.Statements) == 0 || len(a.Statements) > 32 {
		return nil, &abi.Error{Code: abi.CodeLimitExceeded, Message: "batch must hold 1..32 statements"}
	}
	h.writer.Lock()
	defer h.writer.Unlock()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, &abi.Error{Code: abi.CodeBusy, Message: "database busy", Retryable: true}
	}
	defer tx.Rollback()
	out := make([]wireResult, 0, len(a.Statements))
	for _, s := range a.Statements {
		params, herr := decodeParams(s.Params)
		if herr != nil {
			return nil, herr
		}
		w, herr2 := execStmt(tx, ctx, s.SQL, params)
		if herr2 != nil {
			return nil, herr2
		}
		out = append(out, w)
	}
	if err := tx.Commit(); err != nil {
		return nil, &abi.Error{Code: abi.CodeBusy, Message: "commit failed", Retryable: true}
	}
	raw, _ := json.Marshal(out)
	return raw, nil
}
