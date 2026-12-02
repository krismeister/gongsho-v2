//go:build !local

package conformance

import (
	"context"
	"testing"

	"github.com/krismeister/gongsho-v2/internal/snapshots"
)

func TestSnapshotsTursoStub(t *testing.T) {
	snap := snapshots.New()
	if err := snap.Snapshot(context.Background(), "/tmp/a.db", "/tmp/b.db"); err == nil {
		t.Fatal("turso stub Snapshot unexpectedly ok in v0.1")
	}
	if err := snap.Restore(context.Background(), "/tmp/b.db", "/tmp/a.db"); err == nil {
		t.Fatal("turso stub Restore unexpectedly ok in v0.1")
	}
}
