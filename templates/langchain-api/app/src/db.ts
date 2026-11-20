// SQLite access over node:sqlite. Schema is owned by migrations/ (applied
// by the harness migrate verb, never here); this module only reads and
// writes rows.

import { DatabaseSync } from "node:sqlite";

export function openDb(path: string): DatabaseSync {
  return new DatabaseSync(path);
}

export function ensureSession(db: DatabaseSync, id: string): void {
  db.prepare("INSERT OR IGNORE INTO sessions (id) VALUES (?)").run(id);
}

export function sessionExists(db: DatabaseSync, id: string): boolean {
  const row = db.prepare("SELECT id FROM sessions WHERE id = ?").get(id);
  return row !== undefined;
}
