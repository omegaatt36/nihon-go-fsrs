package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
)

func TestSignInCodeWorksOnceUntilItExpires(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	put := func(hash string, userID int64) {
		t.Helper()
		if err := s.PutCode(ctx, hash, userID, now.Add(5*time.Minute)); err != nil {
			t.Fatalf("PutCode: %v", err)
		}
	}
	put("replaced", 1)
	put("current", 1)
	put("other", 2)

	steps := []struct {
		name, hash string
		at         time.Time
		wantID     int64
		wantOK     bool
	}{
		{"replaced by a newer code", "replaced", now, 0, false},
		{"valid", "current", now, 1, true},
		{"used", "current", now, 0, false},
		{"expired", "other", now.Add(5 * time.Minute), 0, false},
		{"unknown", "missing", now, 0, false},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			id, ok, err := s.TakeCode(ctx, step.hash, step.at)
			if err != nil || id != step.wantID || ok != step.wantOK {
				t.Errorf("TakeCode = %d, %v, %v, want %d, %v", id, ok, err, step.wantID, step.wantOK)
			}
		})
	}
}

// The sign-in-code command opens the database of a server that is running.
func TestSignInCodeFromAnotherProcess(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "nihon-go.db")
	server, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open server: %v", err)
	}
	t.Cleanup(func() { server.Close() })
	command, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open command: %v", err)
	}
	code, err := otp.NewStore(command).Issue(ctx, 42)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	command.Close()
	if id, ok, err := otp.NewStore(server).Consume(ctx, code); err != nil || !ok || id != 42 {
		t.Errorf("Consume = %d, %v, %v, want 42", id, ok, err)
	}
}
