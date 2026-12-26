package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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
// schema a fresh install gets from schema_current.sql directly.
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
	got, want := schemaOf(t, migrated.db), schemaOf(t, fresh.db)
	if len(want) < 30 {
		t.Fatalf("only %d schema objects were read", len(want))
	}
	for object := range want {
		if _, ok := got[object]; !ok {
			t.Errorf("schema_current.sql has %s, which no migration makes", object)
		}
	}
	for object, parts := range got {
		if w, ok := want[object]; !ok {
			t.Errorf("a migration makes %s, which schema_current.sql lacks", object)
		} else if !slices.Equal(parts, w) {
			t.Errorf("%s\nmigrated: %q\nfresh:    %q", object, parts, w)
		}
	}
}

// tableOption matches what SQLite's pragmas do not report about a table.
var tableOption = regexp.MustCompile(`(?i)CHECK\s*\([^)]*\)|AUTOINCREMENT|WITHOUT ROWID|STRICT`)

// schemaOf describes every table, index and trigger so that two databases can
// be compared. A column added by ALTER TABLE comes last and is written another
// way than in CREATE TABLE, so a table is described by its parts in name order.
func schemaOf(t *testing.T, db *sql.DB) map[string][]string {
	t.Helper()
	read := func(query string, args ...any) [][2]string {
		t.Helper()
		rows, err := db.Query(query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out [][2]string
		for rows.Next() {
			var pair [2]string
			if err := rows.Scan(&pair[0], &pair[1]); err != nil {
				t.Fatal(err)
			}
			out = append(out, pair)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	schema := map[string][]string{}
	for _, object := range read(`SELECT type || ' ' || name, sql FROM sqlite_master WHERE name NOT LIKE 'sqlite_%'`) {
		name, definition := object[0], object[1]
		table, isTable := strings.CutPrefix(name, "table ")
		if !isTable {
			schema[name] = strings.Fields(strings.ReplaceAll(definition, "IF NOT EXISTS ", ""))
			continue
		}
		var parts []string
		for _, part := range read(`
			SELECT 'column ' || name, concat_ws(' ', type, "notnull", dflt_value, pk) FROM pragma_table_info(?1)
			UNION ALL
			SELECT 'reference ' || "from", concat_ws(' ', "table", "to", on_update, on_delete) FROM pragma_foreign_key_list(?1)
			UNION ALL
			SELECT 'unique', (SELECT group_concat(name) FROM pragma_index_info(i.name)) FROM pragma_index_list(?1) i WHERE origin <> 'c'
			ORDER BY 1, 2`, table) {
			parts = append(parts, part[0]+": "+part[1])
		}
		for _, option := range tableOption.FindAllString(definition, -1) {
			parts = append(parts, strings.Join(strings.Fields(option), " "))
		}
		schema[name] = parts
	}
	return schema
}

// Databases already past a migration never run it again, so an edit to one
// would split them from new installs. testdata/migrations.sha256 holds the hash
// of each in order. Only add lines to it.
func TestReleasedMigrationsNeverChange(t *testing.T) {
	recorded, err := os.ReadFile("testdata/migrations.sha256")
	if err != nil {
		t.Fatal(err)
	}
	hashes := strings.Fields(string(recorded))
	for i, migration := range migrations {
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(migration)))
		switch {
		case i >= len(hashes):
			t.Errorf("migration %d is new: add %s to testdata/migrations.sha256", i+1, hash)
		case hashes[i] != hash:
			t.Errorf("migration %d changed or moved; write a new migration instead", i+1)
		}
	}
	if len(hashes) > len(migrations) {
		t.Errorf("%d migrations are recorded and %d are left; never remove one", len(hashes), len(migrations))
	}
}

func TestRejectUnknownDatabase(t *testing.T) {
	for _, v := range []int{-1, 0, 1, len(migrations) + 1} {
		t.Run(fmt.Sprint(v), func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "unknown.db")
			seedLegacyDB(t, p, 0, func(db *sql.DB) {
				mustExec(t, db, "CREATE TABLE progress(x)")
				mustExec(t, db, fmt.Sprintf("PRAGMA user_version = %d", v))
			})
			before, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if s, err := Open(t.Context(), p); err == nil {
				s.Close()
				t.Fatal("accepted unknown database")
			}
			after, err := os.ReadFile(p)
			if err != nil || string(before) != string(after) {
				t.Fatal("changed unknown database")
			}
		})
	}
}

func TestMigrationRollbackAndRetry(t *testing.T) {
	p := filepath.Join(t.TempDir(), "retry.db")
	seedLegacyDB(t, p, 11, func(db *sql.DB) { mustExec(t, db, "ALTER TABLE daily_plan_settings ADD COLUMN timezone TEXT") })
	if s, err := Open(t.Context(), p); err == nil {
		s.Close()
		t.Fatal("expected migration failure")
	}
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if userVersion(t, db) != 11 {
		t.Fatal("advanced version after failure")
	}
	mustExec(t, db, "ALTER TABLE daily_plan_settings DROP COLUMN timezone")
	if err := migrate(t.Context(), db, p); err != nil {
		t.Fatal(err)
	}
	if userVersion(t, db) != len(migrations) {
		t.Fatal("retry failed")
	}
}

func TestUpgradeEveryVersion(t *testing.T) {
	fresh := openTestStore(t)
	want := schemaOf(t, fresh.db)
	for version := 1; version <= len(migrations); version++ {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "study.db")
			seedLegacyDB(t, path, version, func(db *sql.DB) {
				if version >= 8 {
					mustExec(t, db, `INSERT INTO progress(user_id,item_kind,item_key,direction,due_at,last_seen,stability,correct) VALUES(1,'kana','あ','forward','2026-01-01','2025-12-31',2.5,7)`)
				}
			})
			s, err := Open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if userVersion(t, s.db) != len(migrations) || !maps.EqualFunc(schemaOf(t, s.db), want, slices.Equal[[]string]) {
				t.Fatal("upgrade differs from fresh install")
			}
			if version >= 8 {
				var n int
				if err := s.db.QueryRow("SELECT count(*) FROM progress WHERE user_id=1 AND item_key='あ' AND stability=2.5 AND correct=7").Scan(&n); err != nil || n != 1 {
					t.Fatalf("missing FSRS progress: %v", err)
				}
			}
		})
	}
}
