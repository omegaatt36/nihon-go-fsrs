package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

//go:embed schema_current.sql
var currentSchemaSQL string

//go:embed migrations/*.sql
var migrationFiles embed.FS

var migrations = loadMigrations()

// ReadDir sorts by filename. A gap or duplicate would change the meaning
// of user_version, so reject a broken build before opening any database.
func loadMigrations() []string {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		panic(err)
	}
	steps := make([]string, len(entries))
	for i, entry := range entries {
		if !strings.HasPrefix(entry.Name(), fmt.Sprintf("%04d_", i+1)) {
			panic("unexpected migration sequence at " + entry.Name())
		}
		data, err := migrationFiles.ReadFile("migrations/" + entry.Name())
		if err != nil {
			panic(err)
		}
		steps[i] = string(data)
	}
	return steps
}

// Store wraps the *sql.DB and generated sqlc queries for the progress table.
type Store struct {
	db      *sql.DB
	queries *sqlitedb.Queries
}

// Open opens the SQLite database at path and applies pending migrations.
// It creates missing parent directories, and accepts ":memory:" for tests.
func Open(ctx context.Context, path string) (*Store, error) {
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("sqlite: create db directory %s: %w", dir, err)
			}
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1) // SQLite is single-writer, so extra connections risk "database is locked"

	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 5000;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite: set busy_timeout: %w", err)
	}
	version, _, err := inspectDatabase(ctx, db)
	if err != nil {
		db.Close()
		return nil, err
	}
	if path != ":memory:" {
		if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
			db.Close()
			return nil, fmt.Errorf("sqlite: set journal_mode=WAL: %w", err)
		}
	}

	if version < len(migrations) {
		if err := migrate(ctx, db, path); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Store{db: db, queries: sqlitedb.New(db)}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Keep the writer lock from the version check through commit. A failed
// upgrade leaves the entire database at the version in the backup.
func migrate(ctx context.Context, db *sql.DB, path string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("sqlite: lock for upgrade: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") }()
	version, fresh, err := inspectDatabase(ctx, conn)
	if err != nil {
		return err
	}
	if version == len(migrations) {
		return nil
	}
	start := time.Now()
	if fresh {
		if _, err := conn.ExecContext(ctx, currentSchemaSQL); err != nil {
			return fmt.Errorf("sqlite: apply current schema: %w", err)
		}
	} else {
		backup, err := backupBeforeUpgrade(ctx, path, version)
		if err != nil {
			return fmt.Errorf("sqlite: backup before upgrade from %d: %w", version, err)
		}
		slog.InfoContext(ctx, "sqlite backup complete", "path", backup)
		for i := version; i < len(migrations); i++ {
			if _, err := conn.ExecContext(ctx, migrations[i]); err != nil {
				return fmt.Errorf("sqlite: apply migration %d: %w", i+1, err)
			}
		}
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(migrations))); err != nil {
		return fmt.Errorf("sqlite: set user_version: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("sqlite: commit upgrade: %w", err)
	}
	if !fresh {
		slog.InfoContext(ctx, "sqlite upgrade committed", "from", version, "to", len(migrations), "elapsed", time.Since(start))
	}
	return nil
}

type schemaReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Check the legacy progress columns before enabling WAL on a user-supplied file.
func inspectDatabase(ctx context.Context, db schemaReader) (version int, fresh bool, err error) {
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, false, fmt.Errorf("sqlite: read user_version: %w", err)
	}
	if version < 0 || version > len(migrations) {
		return 0, false, fmt.Errorf("sqlite: unsupported schema version %d (supported 0..%d), use a compatible binary or restore a backup", version, len(migrations))
	}
	// Version 42 stamps existing databases with the NGFS identifier.
	const applicationID = 0x4E474653
	var id int
	if err := db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
		return 0, false, fmt.Errorf("sqlite: read application_id: %w", err)
	}
	if id != applicationID && (id != 0 || version >= 42) {
		return 0, false, fmt.Errorf("sqlite: unexpected application ID %d", id)
	}
	if version == 0 {
		if err := db.QueryRowContext(ctx, "SELECT NOT EXISTS (SELECT 1 FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*')").Scan(&fresh); err != nil {
			return 0, false, fmt.Errorf("sqlite: inspect schema: %w", err)
		}
		if fresh {
			return 0, true, nil
		}
	}
	var known bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='progress')
        AND (SELECT count(*) FROM pragma_table_info('progress') WHERE name IN
        ('user_id','item_kind','item_key','due_at','correct','wrong','last_seen')) = 7
        AND EXISTS(SELECT 1 FROM pragma_table_info('progress') WHERE name = CASE WHEN ? < 8 THEN 'box' ELSE 'stability' END)`, version).Scan(&known); err != nil {
		return 0, false, fmt.Errorf("sqlite: inspect progress: %w", err)
	}
	if !known {
		return 0, false, fmt.Errorf("sqlite: unrecognized database, check the configured path")
	}
	return version, false, nil
}
