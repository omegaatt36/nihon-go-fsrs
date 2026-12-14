package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSetLocalTimezone(t *testing.T) {
	original := time.Local
	t.Cleanup(func() { time.Local = original })
	for _, tt := range []struct {
		name string
		want string
	}{
		{"America/New_York", "America/New_York"},
		{"UTC", "UTC"},
	} {
		t.Run(tt.want, func(t *testing.T) {
			if err := setLocalTimezone(tt.name, ""); err != nil {
				t.Fatal(err)
			}
			if got := time.Local.String(); got != tt.want {
				t.Fatalf("time.Local = %q, want %q", got, tt.want)
			}
		})
	}
	if err := setLocalTimezone("Invalid/Zone", ""); err == nil {
		t.Fatal("expected an invalid timezone error")
	}
}

func TestSetLocalTimezoneWithUnsetTZ(t *testing.T) {
	original := time.Local
	t.Cleanup(func() { time.Local = original })

	dir := t.TempDir()
	target := filepath.Join(dir, "zoneinfo", "America", "New_York")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	localtime := filepath.Join(dir, "localtime")
	relativeTarget := filepath.Join("zoneinfo", "America", "New_York")
	if err := os.Symlink(relativeTarget, localtime); err != nil {
		t.Fatal(err)
	}
	if err := setLocalTimezone("", localtime); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.July, 8, 2, 0, 0, 0, time.UTC)
	if name, day := time.Local.String(), now.Local().Day(); name != "America/New_York" || day != 7 {
		t.Fatalf("local date = %d in %s, want July 7 in America/New_York", day, name)
	}

	if err := setLocalTimezone("", filepath.Join(dir, "missing")); err != nil {
		t.Fatal(err)
	}
	if time.Local != time.UTC {
		t.Fatalf("time.Local = %q, want UTC without a recognized host zone", time.Local)
	}
}
