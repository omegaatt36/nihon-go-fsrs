package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var backupName = regexp.MustCompile(`^upgrade-[0-9]{8}T[0-9]{6}\.[0-9]{9}Z(-v[0-9]+-to-v[0-9]+)\.db$`)

func backupBeforeUpgrade(ctx context.Context, path string, version int) (string, error) {
	dir := filepath.Join(filepath.Dir(path), "backups", filepath.Base(path))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".snapshot-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return "", err
	}

	// VACUUM cannot run inside the writer transaction. This reader sees the
	// last committed state, including frames still in the WAL.
	reader, err := sql.Open("sqlite", path)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	if _, err := reader.ExecContext(ctx, "VACUUM INTO ?", tmp.Name()); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	dest := filepath.Join(dir, fmt.Sprintf("upgrade-%s-v%d-to-v%d.db", stamp, version, len(migrations)))
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return "", err
	}
	if err := pruneBackups(dir, filepath.Base(dest)); err != nil {
		slog.WarnContext(ctx, "sqlite backup cleanup failed", "error", err)
	}
	return dest, nil
}

func pruneBackups(dir, latest string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	// Repeated starts after a failed upgrade share one retention slot.
	kept := map[string]bool{backupName.FindStringSubmatch(latest)[1]: true}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		match := backupName.FindStringSubmatch(e.Name())
		if !e.Type().IsRegular() || match == nil || e.Name() == latest {
			continue
		}
		if !kept[match[1]] && len(kept) < 3 {
			kept[match[1]] = true
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
