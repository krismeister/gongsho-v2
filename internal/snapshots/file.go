//go:build local

package snapshots

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// fileSnapshooter uses safe SQLite APIs. Raw cp of a live WAL database is
// forbidden: Snapshot goes through VACUUM INTO (consistent copy), and
// Restore requires the target to be quiesced (no open writers).
type fileSnapshooter struct{}

func New() Snapshooter { return fileSnapshooter{} }

func (fileSnapshooter) Snapshot(ctx context.Context, dbPath, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	src, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		return err
	}
	defer src.Close()
	// Quote dest as a string literal (single-quote escape only).
	q := "'" + strings.ReplaceAll(destPath, "'", "''") + "'"
	if _, err := src.ExecContext(ctx, "VACUUM INTO "+q); err != nil {
		return fmt.Errorf("vacuum into: %w", err)
	}
	return nil
}

func (fileSnapshooter) Restore(ctx context.Context, snapPath, dbPath string) error {
	_ = ctx
	raw, err := os.ReadFile(snapPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return err
	}
	// Target must be quiesced by the caller; remove WAL sidecars so no
	// stale journal survives the restore.
	for _, suf := range []string{"", "-wal", "-shm", "-journal"} {
		_ = os.Remove(dbPath + suf)
	}
	return os.WriteFile(dbPath, raw, 0o644)
}
