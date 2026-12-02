// Package abi defines the stable platform_v1 RPC contract shared by the
// guest SDK and the trusted host. Wire rules follow docs/02 §4.
package abi

import (
	"context"
	"encoding/json"
)

// Error codes (docs/02 §6). Wire-stable strings.
const (
	CodeInvalidArgument = "INVALID_ARGUMENT"
	CodeDenied          = "DENIED"
	CodeNotFound        = "NOT_FOUND"
	CodeConflict        = "CONFLICT"
	CodeLimitExceeded   = "LIMIT_EXCEEDED"
	CodeBusy            = "BUSY"
	CodeTimeout         = "TIMEOUT"
	CodeNotSupported    = "NOT_SUPPORTED"
	CodeInternal        = "INTERNAL"
)

// Limits (docs/02 §7, enforced host-side; guest validates defensively).
const (
	MaxRPCBytes   = 1 << 20 // 1 MiB per RPC payload/response
	MaxHandles    = 16      // max live response handles per invocation
	MaxHandleAggr = 4 << 20 // 4 MiB aggregate live responses
)

// Error is the typed SDK error. It never carries stack traces.
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	RequestID string `json:"request_id,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Request is the invocation-scoped RPC request. It never carries tenant ID,
// app ID, DB filename, credentials or service URLs for privileged ops;
// the host injects the trusted execution scope.
type Request struct {
	Op        string          `json:"op"`
	Args      json.RawMessage `json:"args,omitempty"`
	TimeoutMs int64           `json:"timeout_ms,omitempty"`
}

// Response is the stored host response. Exactly one dispatch per handle.
type Response struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Transport performs one RPC against the host (or a test fake).
type Transport interface {
	Call(ctx context.Context, op string, args any) (json.RawMessage, error)
}

// Default is the process transport: WASI host imports on wasip1,
// NOT_SUPPORTED stub natively unless tests install a fake.
// The concrete value is assigned by each platform's init.
var Default Transport

// Call dispatches one RPC via the default transport.
func Call(ctx context.Context, op string, args any) (json.RawMessage, error) {
	return Default.Call(ctx, op, args)
}
