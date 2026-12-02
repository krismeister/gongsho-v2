//go:build local

package conformance

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/krismeister/gongsho-v2/internal/snapshots"
)

func TestSnapshotsFileRoundTrip(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	snapPath := filepath.Join(dir, "snaps", "s1.db")

	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE products(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(name) VALUES ('before')`); err != nil {
		t.Fatal(err)
	}
	snap := snapshots.New()
	if err := snap.Snapshot(ctx, dbPath, snapPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO products(name) VALUES ('after')`); err != nil {
		t.Fatal(err)
	}
	db.Close() // quiesce before restore
	if err := snap.Restore(ctx, snapPath, dbPath); err != nil {
		t.Fatal(err)
	}
	db2, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	var count int
	if err := db2.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("restore mismatch: count=%d, want 1 (pre-snapshot state)", count)
	}
}
