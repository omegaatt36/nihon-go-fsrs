package bootstrap

import (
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
		{"", "Asia/Taipei"},
		{"America/New_York", "America/New_York"},
		{"UTC", "UTC"},
	} {
		t.Run(tt.want, func(t *testing.T) {
			if err := setLocalTimezone(tt.name); err != nil {
				t.Fatal(err)
			}
			if got := time.Local.String(); got != tt.want {
				t.Fatalf("time.Local = %q, want %q", got, tt.want)
			}
		})
	}
	if err := setLocalTimezone("Invalid/Zone"); err == nil {
		t.Fatal("expected an invalid timezone error")
	}
}
