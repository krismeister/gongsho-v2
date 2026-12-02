//go:build !wasip1

package abi

import (
	"context"
	"encoding/json"
)

// nativeStub fails closed: native binaries have no host imports.
type nativeStub struct{}

func init() { Default = nativeStub{} }

func (nativeStub) Call(_ context.Context, op string, _ any) (json.RawMessage, error) {
	return nil, &Error{Code: CodeNotSupported, Message: "no host transport in native build (op " + op + ")"}
}

// FuncTransport adapts a test function to a Transport.
type FuncTransport struct {
	Fn func(ctx context.Context, op string, args any) (json.RawMessage, error)
}

func (f FuncTransport) Call(ctx context.Context, op string, args any) (json.RawMessage, error) {
	return f.Fn(ctx, op, args)
}

// SetTestTransport installs a fake transport, returning a restore func.
func SetTestTransport(fn func(ctx context.Context, op string, args any) (json.RawMessage, error)) func() {
	prev := Default
	Default = FuncTransport{Fn: fn}
	return func() { Default = prev }
}
