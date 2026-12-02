//go:build !wasip1

package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

// GuestMemoryPages caps guest linear memory at 128 MiB (docs/02 §7).
const GuestMemoryPages = 2048

// CallResult is the observed outcome of one Wasm invocation.
type CallResult struct {
	Status  int
	Headers map[string][]string
	Body    []byte
	Logs    []LogEntry
	Stderr  string
}

// Runner reuses one runtime + compiled module across invocations (warm
// path). The platform_v1 host module is instantiated once; each Invoke
// swaps in a fresh per-invocation Host. Invokes are single-flight per
// Runner (fresh guest per request, serialized like one worker).
type Runner struct {
	rt       wazero.Runtime
	compiled wazero.CompiledModule

	mu  sync.Mutex // guards cur
	cur *Host

	flight sync.Mutex // serializes Invoke
}

// NewRunner compiles wasmBytes once under a fresh runtime.
// The runtime caps every guest memory at 128 MiB and ends executions
// whose context is done (fault containment).
func NewRunner(ctx context.Context, wasmBytes []byte) (*Runner, error) {
	r := &Runner{}
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithMemoryLimitPages(GuestMemoryPages).
		WithCloseOnContextDone(true))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		rt.Close(ctx)
		return nil, err
	}
	if _, err := rt.NewHostModuleBuilder("platform_v1").
		NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, reqPtr, reqLen uint32) uint32 {
			h := r.current()
			if h == nil {
				return 0
			}
			mem := mod.Memory()
			req, ok := mem.Read(reqPtr, reqLen)
			if !ok {
				return 0
			}
			return h.Dispatch(ctx, append([]byte(nil), req...))
		}).Export("call").
		NewFunctionBuilder().
		WithFunc(func(_ context.Context, handle uint32) uint32 {
			h := r.current()
			if h == nil {
				return 0
			}
			return h.ResponseLen(handle)
		}).Export("response_len").
		NewFunctionBuilder().
		WithFunc(func(_ context.Context, mod api.Module, handle, dstPtr, dstCap uint32) uint32 {
			h := r.current()
			if h == nil {
				return 0
			}
			b, ok := h.ResponseRead(handle)
			if !ok || uint32(len(b)) > dstCap {
				return 0
			}
			if !mod.Memory().Write(dstPtr, b) {
				return 0
			}
			return uint32(len(b))
		}).Export("response_read").
		NewFunctionBuilder().
		WithFunc(func(_ context.Context, handle uint32) {
			if h := r.current(); h != nil {
				h.ResponseDrop(handle)
			}
		}).Export("response_drop").
		Instantiate(ctx); err != nil {
		rt.Close(ctx)
		return nil, err
	}
	compiled, err := rt.CompileModule(ctx, wasmBytes)
	if err != nil {
		rt.Close(ctx)
		return nil, err
	}
	r.rt, r.compiled = rt, compiled
	return r, nil
}

func (r *Runner) current() *Host {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cur
}

// Close releases the runtime.
func (r *Runner) Close(ctx context.Context) error { return r.rt.Close(ctx) }

// Invoke runs one fresh guest instance: stdin carries the request envelope,
// stdout carries exactly one response envelope.
func (r *Runner) Invoke(ctx context.Context, reqEnvelope []byte, dbPath string, scope Scope) (*CallResult, error) {
	r.flight.Lock()
	defer r.flight.Unlock()
	h, err := Open(dbPath, scope)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	r.mu.Lock()
	r.cur = h
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.cur = nil
		r.mu.Unlock()
	}()

	var stdout, stderr bytes.Buffer
	cfg := wazero.NewModuleConfig().
		WithStdin(bytes.NewReader(reqEnvelope)).
		WithStdout(&stdout).
		WithStderr(&stderr)
	// Instantiate runs _start; a clean exit surfaces as an exit error.
	_, runErr := r.rt.InstantiateModule(ctx, r.compiled, cfg)
	if runErr != nil {
		if exitErr, ok := runErr.(*sys.ExitError); ok && exitErr.ExitCode() == 0 {
			// clean exit, result is on stdout
		} else {
			return nil, fmt.Errorf("guest trapped: %w (stderr: %s)", runErr, stderr.String())
		}
	}
	var env struct {
		Status  int                 `json:"status"`
		Headers map[string][]string `json:"headers"`
		BodyB64 string              `json:"body_b64"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		return nil, fmt.Errorf("bad response envelope: %w (stdout=%q stderr=%q)", err, stdout.String(), stderr.String())
	}
	body, err := base64.StdEncoding.DecodeString(env.BodyB64)
	if err != nil {
		return nil, fmt.Errorf("bad body_b64: %w", err)
	}
	return &CallResult{
		Status: env.Status, Headers: env.Headers, Body: body,
		Logs: h.Logs(), Stderr: stderr.String(),
	}, nil
}

// RequestEnvelope builds a stdin envelope for one HTTP-shaped call.
func RequestEnvelope(method, path, query string, headers map[string][]string, body []byte, requestID string) []byte {
	b64 := ""
	if body != nil {
		b64 = base64.StdEncoding.EncodeToString(body)
	}
	raw, _ := json.Marshal(map[string]any{
		"method": method, "path": path, "query": query,
		"headers": headers, "body_b64": b64,
		"request_id": requestID, "deadline_unix_ms": 1796150000000,
	})
	return raw
}
