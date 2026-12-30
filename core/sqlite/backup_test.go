package sqlite

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "study.db")
	seedLegacyDB(t, path, 40, func(db *sql.DB) {
		mustExec(t, db, `INSERT INTO own_texts(user_id,title,sentences,meanings,by_ai,created_at) VALUES(1,'test','a','b',0,'2026-01-01')`)
	})
	for range 2 {
		s, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if count(t, s.db, "own_texts") != 1 {
			t.Fatal("lost text")
		}
		s.Close()
	}
	files, err := filepath.Glob(filepath.Join(dir, "backups", "study.db", "*.db"))
	if err != nil || len(files) != 1 {
		t.Fatalf("backups %v: %v", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(dir, "restored.db")
	if err := os.WriteFile(restored, data, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", restored)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if userVersion(t, db) != 40 || count(t, db, "own_texts") != 1 {
		t.Fatal("invalid snapshot")
	}
	s, err := Open(t.Context(), restored)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if userVersion(t, s.db) != len(migrations) || count(t, s.db, "own_texts") != 1 {
		t.Fatal("restored upgrade failed")
	}
}

func TestBackupFailureStopsUpgrade(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "study.db")
	seedLegacyDB(t, path, 40, func(*sql.DB) {})
	if err := os.WriteFile(filepath.Join(dir, "backups"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(t.Context(), path); err == nil {
		s.Close()
		t.Fatal("upgraded without backup")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if userVersion(t, db) != 40 {
		t.Fatal("changed database")
	}
}

func TestConcurrentUpgrade(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "study.db")
	seedLegacyDB(t, path, 40, func(db *sql.DB) { mustExec(t, db, "PRAGMA journal_mode=WAL") })
	results := make(chan error, 2)
	for range 2 {
		go func() {
			s, err := Open(t.Context(), path)
			if err == nil {
				err = s.Close()
			}
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	files, err := filepath.Glob(filepath.Join(dir, "backups", "study.db", "*.db"))
	if err != nil || len(files) != 1 {
		t.Fatalf("backups %v: %v", files, err)
	}
}

func TestApplicationID(t *testing.T) {
	for _, v := range []int{0, 41} {
		p := filepath.Join(t.TempDir(), "study.db")
		seedLegacyDB(t, p, v, func(*sql.DB) {})
		s, err := Open(t.Context(), p)
		if err != nil {
			t.Fatal(err)
		}
		var id int
		if err := s.db.QueryRow("PRAGMA application_id").Scan(&id); err != nil || id != 0x4E474653 {
			t.Fatalf("id %d: %v", id, err)
		}
		mustExec(t, s.db, "PRAGMA application_id=123")
		s.Close()
		if s, err := Open(t.Context(), p); err == nil {
			s.Close()
			t.Fatal("accepted foreign application ID")
		}
	}
}

func TestBackupRetention(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"manual.db", "upgrade-20260101T000000.000000000Z-v1-to-v2.db", "upgrade-20260102T000000.000000000Z-v2-to-v3.db", "upgrade-20260103T000000.000000000Z-v3-to-v4.db", "upgrade-20260104T000000.000000000Z-v4-to-v5.db", "upgrade-20260105T000000.000000000Z-v4-to-v5.db"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneBackups(dir, "upgrade-20260105T000000.000000000Z-v4-to-v5.db"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 4 || entries[0].Name() != "manual.db" || entries[1].Name() != "upgrade-20260102T000000.000000000Z-v2-to-v3.db" {
		t.Fatalf("%v %v", entries, err)
	}
}
