package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// seedLegacyDB builds a database exactly as a deployed binary left it before the FSRS migration:
// the first fsrsIndex migrations applied in order, with user_version set to match. It bypasses
// Store/migrate on purpose, so the pre-upgrade state is constructed independently of the step
// under test.
func seedLegacyDB(t *testing.T, path string, fsrsIndex int, seed func(db *sql.DB)) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("seedLegacyDB: open: %v", err)
	}
	defer db.Close()

	for i := range fsrsIndex {
		if _, err := db.Exec(migrations[i]); err != nil {
			t.Fatalf("seedLegacyDB: apply migration %d: %v", i, err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", fsrsIndex)); err != nil {
		t.Fatalf("seedLegacyDB: set user_version: %v", err)
	}
	seed(db)
}

// migrationIndex is the position of step in migrations, so a test seeds "one version behind"
// that step without hard-coding an offset from the end of the slice.
func migrationIndex(t *testing.T, step string) int {
	t.Helper()
	i := slices.Index(migrations, step)
	if i < 0 {
		t.Fatal("migration is not in the migrations slice")
	}
	return i
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	return v
}

func progressColumns(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT name || ' ' || type FROM pragma_table_info('progress') ORDER BY cid")
	if err != nil {
		t.Fatalf("table_info(progress): %v", err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		cols = append(cols, c)
	}
	return cols
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// The FSRS migration discards Leitner progress, since a box carries no stability to seed from, and
// leaves every other table alone.
func TestFSRSMigrationDiscardsProgressKeepsOtherTables(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "leitner.db")
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Format(timeLayout)
	fsrsIndex := 7

	seedLegacyDB(t, path, fsrsIndex, func(db *sql.DB) {
		mustExec(t, db, `INSERT INTO progress (user_id, item_kind, item_key, direction, box, due_at, correct, wrong, last_seen) VALUES (1, 'kana', 'あ', '', 3, ?, 5, 1, ?)`, now, now)
		mustExec(t, db, `INSERT INTO progress (user_id, item_kind, item_key, direction, box, due_at, correct, wrong, last_seen) VALUES (2, 'vocab', '水	みず', 'kanji_to_reading', 1, ?, 1, 2, ?)`, now, now)
		mustExec(t, db, `INSERT INTO word_mark (user_id, item_key, mark) VALUES (1, '水	みず', 'weak')`)
		mustExec(t, db, `INSERT INTO daily_activity (user_id, day) VALUES (1, '2026-01-01')`)
	})

	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open (runs the FSRS migration) failed: %v", err)
	}
	defer store.Close()

	if got := userVersion(t, store.db); got != len(migrations) {
		t.Errorf("user_version after migration = %d, want %d (len(migrations))", got, len(migrations))
	}
	if n := count(t, store.db, "progress"); n != 0 {
		t.Errorf("progress rows after migration = %d, want 0 (Leitner progress is discarded)", n)
	}
	if n := count(t, store.db, "word_mark"); n != 1 {
		t.Errorf("word_mark rows after migration = %d, want 1 (untouched)", n)
	}
	if n := count(t, store.db, "daily_activity"); n != 1 {
		t.Errorf("daily_activity rows after migration = %d, want 1 (untouched)", n)
	}

	p := study.Progress{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", Stability: 1, Difficulty: 5, DueAt: time.Now(), LastSeen: time.Now()}
	if err := store.Upsert(ctx, p); err != nil {
		t.Fatalf("Upsert into migrated progress table failed: %v", err)
	}

	// Re-opening a migrated database must be a no-op.
	if err := store.Close(); err != nil {
		t.Fatalf("close after migration: %v", err)
	}
	store2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open on an already-migrated DB failed: %v", err)
	}
	defer store2.Close()
	if n := count(t, store2.db, "progress"); n != 1 {
		t.Errorf("progress rows after re-open = %d, want the 1 row written since migrating", n)
	}
}

// Every step from the oldest deployed schema must reach the current version, and land on the same
// progress shape a fresh install gets from schema_current.sql directly.
func TestMigrationFromOldestVersionMatchesFreshSchema(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	migratedPath := filepath.Join(dir, "oldest.db")
	seedLegacyDB(t, migratedPath, 1, func(db *sql.DB) {
		mustExec(t, db, `INSERT INTO progress (user_id, item_kind, item_key, box, due_at, correct, wrong, last_seen) VALUES (1, 'kana', 'あ', 3, '2026-01-01T00:00:00Z', 5, 1, '2026-01-01T00:00:00Z')`)
	})
	migrated, err := Open(ctx, migratedPath)
	if err != nil {
		t.Fatalf("Open (oldest schema) failed: %v", err)
	}
	defer migrated.Close()

	fresh, err := Open(ctx, filepath.Join(dir, "fresh.db"))
	if err != nil {
		t.Fatalf("Open (fresh) failed: %v", err)
	}
	defer fresh.Close()

	if got := userVersion(t, migrated.db); got != len(migrations) {
		t.Errorf("migrated user_version = %d, want %d", got, len(migrations))
	}
	if got := userVersion(t, fresh.db); got != len(migrations) {
		t.Errorf("fresh user_version = %d, want %d", got, len(migrations))
	}
	if got, want := progressColumns(t, migrated.db), progressColumns(t, fresh.db); !slices.Equal(got, want) {
		t.Errorf("migrated progress columns = %v, want the fresh schema's %v", got, want)
	}
}
