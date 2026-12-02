// Package db is the guest database SDK (docs/02 §5). One DB per app+env,
// chosen by the host; the guest never names files or tenants.
package db

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/krismeister/gongsho-v2/sdk/go/abi"
)

// Statement is one authorized DML statement in a batch.
type Statement struct {
	SQL  string `json:"sql"`
	Args []any  `json:"args"`
}

// Value is a tagged wire value preserving SQLite types.
type Value struct {
	Type  string `json:"t"`
	Value any    `json:"v,omitempty"`
}

// Rows is a bounded materialized result.
type Rows struct {
	Columns []string  `json:"columns"`
	Values  [][]Value `json:"rows"`
}

// Result is a committed write outcome.
type Result struct {
	RowsAffected int64  `json:"rows_affected"`
	LastInsertID *int64 `json:"last_insert_id,omitempty"`
}

// Query runs exactly one read-only statement; bounded, never truncated.
func Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	raw, err := abi.Call(ctx, "db.query", map[string]any{"sql": sql, "params": encodeParams(args)})
	if err != nil {
		return Rows{}, err
	}
	var out Rows
	if err := json.Unmarshal(raw, &out); err != nil {
		return Rows{}, &abi.Error{Code: abi.CodeInternal, Message: "decode rows: " + err.Error()}
	}
	return out, nil
}

// wireResult mirrors the host wire shape: 64-bit integers travel as decimal
// strings (docs/02 §5).
type wireResult struct {
	RowsAffected string  `json:"rows_affected"`
	LastInsertID *string `json:"last_insert_id,omitempty"`
}

func decodeResult(raw json.RawMessage) (Result, error) {
	var w wireResult
	if err := json.Unmarshal(raw, &w); err != nil {
		return Result{}, &abi.Error{Code: abi.CodeInternal, Message: "decode result: " + err.Error()}
	}
	ra, err := strconv.ParseInt(w.RowsAffected, 10, 64)
	if err != nil {
		return Result{}, &abi.Error{Code: abi.CodeInternal, Message: "bad rows_affected"}
	}
	out := Result{RowsAffected: ra}
	if w.LastInsertID != nil {
		id, err := strconv.ParseInt(*w.LastInsertID, 10, 64)
		if err != nil {
			return Result{}, &abi.Error{Code: abi.CodeInternal, Message: "bad last_insert_id"}
		}
		out.LastInsertID = &id
	}
	return out, nil
}

// Exec runs one authorized DML statement, committed before success.
func Exec(ctx context.Context, sql string, args ...any) (Result, error) {
	raw, err := abi.Call(ctx, "db.exec", map[string]any{"sql": sql, "params": encodeParams(args)})
	if err != nil {
		return Result{}, err
	}
	return decodeResult(raw)
}

// Batch runs an ordered atomic write transaction; all-or-nothing.
func Batch(ctx context.Context, stmts []Statement) ([]Result, error) {
	raw, err := abi.Call(ctx, "db.batch", map[string]any{"statements": stmts})
	if err != nil {
		return nil, err
	}
	var wires []wireResult
	if err := json.Unmarshal(raw, &wires); err != nil {
		return nil, &abi.Error{Code: abi.CodeInternal, Message: "decode batch: " + err.Error()}
	}
	out := make([]Result, 0, len(wires))
	for _, w := range wires {
		ra, err := strconv.ParseInt(w.RowsAffected, 10, 64)
		if err != nil {
			return nil, &abi.Error{Code: abi.CodeInternal, Message: "bad rows_affected"}
		}
		r := Result{RowsAffected: ra}
		if w.LastInsertID != nil {
			id, err := strconv.ParseInt(*w.LastInsertID, 10, 64)
			if err != nil {
				return nil, &abi.Error{Code: abi.CodeInternal, Message: "bad last_insert_id"}
			}
			r.LastInsertID = &id
		}
		out = append(out, r)
	}
	return out, nil
}

func encodeParams(args []any) []any {
	out := make([]any, 0, len(args))
	for _, a := range args {
		out = append(out, EncodeValue(a))
	}
	return out
}

// EncodeValue maps Go values to tagged wire values. Unsupported types
// (non-finite floats, structs, arbitrary pointers) are rejected by the
// host; nil/bool/int/float/string/bytes are accepted.
func EncodeValue(a any) any {
	switch v := a.(type) {
	case nil:
		return map[string]any{"t": "null"}
	case bool:
		if v {
			return map[string]any{"t": "i64", "v": "1"}
		}
		return map[string]any{"t": "i64", "v": "0"}
	case int:
		return map[string]any{"t": "i64", "v": fmt.Sprint(v)}
	case int64:
		return map[string]any{"t": "i64", "v": fmt.Sprint(v)}
	case float64:
		return map[string]any{"t": "f64", "v": v}
	case string:
		return map[string]any{"t": "text", "v": v}
	case []byte:
		return map[string]any{"t": "blob", "v": base64.StdEncoding.EncodeToString(v)}
	default:
		return map[string]any{"t": "text", "v": fmt.Sprint(v)}
	}
}
