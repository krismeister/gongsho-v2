// Package snapshots owns consistent DB snapshots (docs/02 §5.x, 03 §B2).
// Build-selected via -tags local: never guest-requestable.
package snapshots

import "context"

// Snapshooter takes and restores consistent snapshots. The CLI calls this
// interface and never branches on tags.
type Snapshooter interface {
	Snapshot(ctx context.Context, dbPath, destPath string) error
	Restore(ctx context.Context, snapPath, dbPath string) error
}
