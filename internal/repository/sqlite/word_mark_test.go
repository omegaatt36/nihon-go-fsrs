package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Seeds a database one version behind the word-mark migration, the state a
// deployed binary carries before that step applies.
func seedPreWordMarkDB(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("seedPreWordMarkDB: open: %v", err)
	}
	defer db.Close()

	wordMarkIndex := migrationIndex(t, migrationAddWordMarks)
	for i := range wordMarkIndex {
		if _, err := db.Exec(migrations[i]); err != nil {
			t.Fatalf("seedPreWordMarkDB: apply migration %d: %v", i, err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", wordMarkIndex)); err != nil {
		t.Fatalf("seedPreWordMarkDB: set user_version: %v", err)
	}
}

func assertWordMarkSchema(t *testing.T, ctx context.Context, s *Store) {
	t.Helper()

	var createSQL string
	if err := s.db.QueryRowContext(ctx, "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'word_mark'").Scan(&createSQL); err != nil {
		t.Fatalf("word_mark table missing after Open: %v", err)
	}
	if !strings.Contains(createSQL, "WITHOUT ROWID") {
		t.Errorf("word_mark is not WITHOUT ROWID: %s", createSQL)
	}

	if _, err := s.db.ExecContext(ctx, "INSERT INTO word_mark (user_id, item_key, mark) VALUES (?, ?, ?)", 42, "水\tみず", "weak"); err != nil {
		t.Fatalf("insert mark: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO word_mark (user_id, item_key, mark) VALUES (?, ?, ?)", 42, "水\tみず", "weak"); err == nil {
		t.Error("duplicate (user_id, item_key) insert succeeded; PRIMARY KEY (user_id, item_key) is not enforced")
	}
}

func TestFreshDatabaseHasWordMarkTable(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	assertWordMarkSchema(t, ctx, s)

	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != len(migrations) {
		t.Errorf("user_version = %d, want %d (len(migrations))", version, len(migrations))
	}
}

func TestMigrationAddsWordMarkTable(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pre-word-mark.db")

	seedPreWordMarkDB(t, path)

	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open (word-mark upgrade path) failed: %v", err)
	}
	defer store.Close()

	var version int
	if err := store.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version after migration: %v", err)
	}
	if version != len(migrations) {
		t.Errorf("user_version after migration = %d, want %d (len(migrations))", version, len(migrations))
	}

	assertWordMarkSchema(t, ctx, store)
}
