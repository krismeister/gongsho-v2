//go:build !local

package snapshots

import (
	"context"
	"errors"
)

// ErrNotSupported marks the v0.1 Turso path: stub only, full wiring is the
// second slice of B2.
var ErrNotSupported = errors.New("NOT_SUPPORTED: turso snapshot backend not wired in v0.1")

type tursoSnapshooter struct{}

func New() Snapshooter { return tursoSnapshooter{} }

func (tursoSnapshooter) Snapshot(_ context.Context, _, _ string) error {
	return ErrNotSupported
}

func (tursoSnapshooter) Restore(_ context.Context, _, _ string) error {
	return ErrNotSupported
}
