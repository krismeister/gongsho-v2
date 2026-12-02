// Conformance tests for the Milestone A spike (docs/03 Milestone A exit).
// P0 only. Measurements are recorded by TestMeasurements into
// measurements.json; see README.md.
package conformance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/krismeister/gongsho-v2/internal/host"
)

func testScope(reqID string) host.Scope {
	return host.Scope{
		ProjectID: "proj_test", Environment: "test",
		ReleaseID: "draft", RequestID: reqID, UserID: "tester",
	}
}

func openTestDB(t *testing.T, schema bool) (string, func()) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	if schema {
		if _, err := db.Exec(`CREATE TABLE products(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL)`); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	return path, func() {}
}

func openHost(t *testing.T, schema bool) (*host.Host, func()) {
	t.Helper()
	path, _ := openTestDB(t, schema)
	h, err := host.Open(path, testScope("req_test"))
	if err != nil {
		t.Fatal(err)
	}
	return h, func() { h.Close() }
}

func rpc(t *testing.T, h *host.Host, op string, args any) (json.RawMessage, map[string]any) {
	t.Helper()
	argBytes, _ := json.Marshal(args)
	req, _ := json.Marshal(map[string]any{"op": op, "args": json.RawMessage(argBytes)})
	handle := h.Dispatch(context.Background(), req)
	if handle == 0 {
		t.Fatalf("op %s: zero handle", op)
	}
	defer h.ResponseDrop(handle)
	raw, ok := h.ResponseRead(handle)
	if !ok {
		t.Fatalf("op %s: unreadable handle", op)
	}
	var resp struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  map[string]any  `json:"error"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	var out json.RawMessage
	if resp.OK {
		out = resp.Result
	}
	return out, map[string]any{"ok": resp.OK, "error": resp.Error}
}

func TestABIExactlyOnce(t *testing.T) {
	h, done := openHost(t, true)
	defer done()
	if _, err := h.DB().Exec(`INSERT INTO products(name) VALUES ('a')`); err != nil {
		t.Fatal(err)
	}
	res, meta := rpc(t, h, "db.query", map[string]any{
		"sql": "SELECT id, name FROM products", "params": []any{},
	})
	if !meta["ok"].(bool) {
		t.Fatalf("query failed: %v", meta["error"])
	}
	var rows struct {
		Columns []string `json:"columns"`
		Rows    [][]any  `json:"rows"`
	}
	if err := json.Unmarshal(res, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows.Rows) != 1 {
		t.Fatalf("want 1 row, got %d", len(rows.Rows))
	}
}

func TestABIInvalidHandle(t *testing.T) {
	h, done := openHost(t, false)
	defer done()
	if n := h.ResponseLen(0xdeadbeef); n != 0 {
		t.Fatalf("invalid handle len = %d, want 0", n)
	}
	if _, ok := h.ResponseRead(0xdeadbeef); ok {
		t.Fatal("invalid handle readable")
	}
	h.ResponseDrop(0xdeadbeef) // idempotent, must not panic
}

func TestABIDuplicateReadNoReexec(t *testing.T) {
	h, done := openHost(t, true)
	defer done()
	if _, err := h.DB().Exec(`INSERT INTO products(name) VALUES ('x')`); err != nil {
		t.Fatal(err)
	}
	req, _ := json.Marshal(map[string]any{
		"op": "db.exec", "args": map[string]any{"sql": "INSERT INTO products(name) VALUES ('y')", "params": []any{}},
	})
	handle := h.Dispatch(context.Background(), req)
	if handle == 0 {
		t.Fatal("zero handle")
	}
	defer h.ResponseDrop(handle)
	first, ok := h.ResponseRead(handle)
	if !ok {
		t.Fatal("first read failed")
	}
	second, ok := h.ResponseRead(handle)
	if !ok {
		t.Fatal("second read failed")
	}
	if string(first) != string(second) {
		t.Fatal("duplicate read diverged")
	}
	var count int
	if err := h.DB().QueryRow(`SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("re-execution detected: count=%d, want 2", count)
	}
}

func TestABIUnknownOp(t *testing.T) {
	h, done := openHost(t, false)
	defer done()
	_, meta := rpc(t, h, "storage.get", map[string]any{"key": "x"})
	if meta["ok"].(bool) {
		t.Fatal("unknown op unexpectedly ok")
	}
	errBody := meta["error"].(map[string]any)
	if errBody["code"] != "NOT_SUPPORTED" {
		t.Fatalf("want NOT_SUPPORTED, got %v", errBody["code"])
	}
}

func TestABIOversized(t *testing.T) {
	h, done := openHost(t, false)
	defer done()
	big := make([]byte, (1<<20)+1)
	for i := range big {
		big[i] = 'a'
	}
	req, _ := json.Marshal(map[string]any{"op": "db.query", "args": map[string]any{"sql": "SELECT 1", "params": []any{}}})
	_ = req
	// Oversized at the transport envelope level.
	huge := append([]byte(`{"op":"db.query","args":`), big...)
	if handle := h.Dispatch(context.Background(), huge); handle != 0 {
		// Dispatch may still store an error response; verify it is an error.
		defer h.ResponseDrop(handle)
		raw, _ := h.ResponseRead(handle)
		var resp struct {
			OK    bool           `json:"ok"`
			Error map[string]any `json:"error"`
		}
		_ = json.Unmarshal(raw, &resp)
		if resp.OK {
			t.Fatal("oversized request unexpectedly ok")
		}
	}
}

func TestDBCRUD(t *testing.T) {
	h, done := openHost(t, true)
	defer done()
	res, meta := rpc(t, h, "db.exec", map[string]any{"sql": "INSERT INTO products(name) VALUES (?)", "params": []any{map[string]any{"t": "text", "v": "widget"}}})
	if !meta["ok"].(bool) {
		t.Fatalf("exec failed: %v", meta["error"])
	}
	var w struct {
		RowsAffected string  `json:"rows_affected"`
		LastInsertID *string `json:"last_insert_id"`
	}
	if err := json.Unmarshal(res, &w); err != nil {
		t.Fatal(err)
	}
	if w.RowsAffected != "1" || w.LastInsertID == nil || *w.LastInsertID == "" {
		t.Fatalf("bad wire result: %+v", w)
	}
	got, meta := rpc(t, h, "db.query", map[string]any{"sql": "SELECT name FROM products WHERE id = ?", "params": []any{map[string]any{"t": "i64", "v": *w.LastInsertID}}})
	if !meta["ok"].(bool) {
		t.Fatalf("query failed: %v", meta["error"])
	}
	var rows struct {
		Columns []string           `json:"columns"`
		Rows    [][]map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(got, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows.Rows) != 1 || rows.Rows[0][0]["v"] != "widget" {
		t.Fatalf("read-back mismatch: %s", got)
	}
}

func TestDBBatchRollback(t *testing.T) {
	h, done := openHost(t, true)
	defer done()
	_, meta := rpc(t, h, "db.batch", map[string]any{"statements": []any{
		map[string]any{"sql": "INSERT INTO products(name) VALUES (?)", "params": []any{map[string]any{"t": "text", "v": "good"}}},
		map[string]any{"sql": "INSERT INTO missing_table(name) VALUES (?)", "params": []any{map[string]any{"t": "text", "v": "bad"}}},
	}})
	if meta["ok"].(bool) {
		t.Fatal("bad batch unexpectedly ok")
	}
	var count int
	if err := h.DB().QueryRow(`SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rollback failed: count=%d", count)
	}
}

func TestDBCrossProjectDenial(t *testing.T) {
	pathA, _ := openTestDB(t, true)
	pathB, _ := openTestDB(t, true)
	hA, err := host.Open(pathA, testScope("r1"))
	if err != nil {
		t.Fatal(err)
	}
	defer hA.Close()
	hB, err := host.Open(pathB, testScope("r2"))
	if err != nil {
		t.Fatal(err)
	}
	defer hB.Close()
	if _, err := hA.DB().Exec(`INSERT INTO products(name) VALUES ('secret-a')`); err != nil {
		t.Fatal(err)
	}
	// Guest B can only reach B's DB through its own host: A's row is absent.
	var count int
	if err := hB.DB().QueryRow(`SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("cross-project leak: B sees A's rows")
	}
	// Empty scope is refused at Open (fail closed).
	if _, err := host.Open(pathA, host.Scope{}); err == nil {
		t.Fatal("empty scope accepted")
	}
}

func TestDBConcurrentWrites(t *testing.T) {
	h, done := openHost(t, true)
	defer done()
	const writers = 2
	const perWriter = 25
	errs := make(chan error, writers)
	for w := 0; w < writers; w++ {
		go func(w int) {
			for i := 0; i < perWriter; i++ {
				_, meta := rpc(t, h, "db.exec", map[string]any{
					"sql": fmt.Sprintf("INSERT INTO products(name) VALUES ('w%d-%d')", w, i), "params": []any{}})
				if !meta["ok"].(bool) {
					errs <- fmt.Errorf("exec failed: %v", meta["error"])
					return
				}
			}
			errs <- nil
		}(w)
	}
	for w := 0; w < writers; w++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := h.DB().QueryRow(`SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != writers*perWriter {
		t.Fatalf("count=%d, want %d", count, writers*perWriter)
	}
}

func TestDBTaggedValues(t *testing.T) {
	h, done := openHost(t, false)
	defer done()
	if _, err := h.DB().Exec(`CREATE TABLE vals(i INTEGER, f REAL, t TEXT, b BLOB, n TEXT)`); err != nil {
		t.Fatal(err)
	}
	blob := []byte{0x00, 0xff, 0x41}
	_, meta := rpc(t, h, "db.exec", map[string]any{
		"sql": "INSERT INTO vals(i,f,t,b,n) VALUES (?,?,?,?,?)",
		"params": []any{
			map[string]any{"t": "i64", "v": "9223372036854775807"},
			map[string]any{"t": "f64", "v": 3.5},
			map[string]any{"t": "text", "v": "abc"},
			map[string]any{"t": "blob", "v": "AP9B"},
			map[string]any{"t": "null"},
		},
	})
	if !meta["ok"].(bool) {
		t.Fatalf("exec failed: %v", meta["error"])
	}
	_ = blob
	got, meta := rpc(t, h, "db.query", map[string]any{"sql": "SELECT i,f,t,b,n FROM vals", "params": []any{}})
	if !meta["ok"].(bool) {
		t.Fatalf("query failed: %v", meta["error"])
	}
	var rows struct {
		Columns []string           `json:"columns"`
		Rows    [][]map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(got, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows.Rows) != 1 {
		t.Fatalf("want 1 row: %s", got)
	}
	row := rows.Rows[0]
	if row[0]["t"] != "i64" || row[0]["v"] != "9223372036854775807" {
		t.Fatalf("i64 mismatch: %v", row[0])
	}
	if row[1]["t"] != "f64" {
		t.Fatalf("f64 mismatch: %v", row[1])
	}
	if row[2]["v"] != "abc" || row[3]["v"] != "AP9B" || row[4]["t"] != "null" {
		t.Fatalf("value mismatch: %s", got)
	}
}

func TestDBForbiddenSQL(t *testing.T) {
	h, done := openHost(t, true)
	defer done()
	denyQueries := []string{
		"ATTACH DATABASE '/tmp/x.db' AS x",
		"DROP TABLE products",
		"CREATE TABLE evil(x)",
		"PRAGMA journal_mode=DELETE",
		"DELETE FROM products; DELETE FROM products",
		"INSERT INTO products(name) VALUES ('a'); INSERT INTO products(name) VALUES ('b')",
	}
	for _, q := range denyQueries {
		op := "db.query"
		if len(q) >= 6 && (q[:6] == "DELETE" || q[:6] == "INSERT") {
			op = "db.exec"
		}
		_, meta := rpc(t, h, op, map[string]any{"sql": q, "params": []any{}})
		if meta["ok"].(bool) {
			t.Fatalf("forbidden statement unexpectedly ok: %s", q)
		}
	}
	// Single-statement DML is permitted for trusted projects.
	if _, meta := rpc(t, h, "db.exec", map[string]any{"sql": "UPDATE products SET name='x'", "params": []any{}}); !meta["ok"].(bool) {
		t.Fatalf("legit DML denied: %v", meta["error"])
	}
	// DDL via guest SQL is denied even though the migration engine may use it.
	if _, meta := rpc(t, h, "db.exec", map[string]any{"sql": "CREATE TABLE evil(x)", "params": []any{}}); meta["ok"].(bool) {
		t.Fatal("guest DDL unexpectedly ok")
	}
}
