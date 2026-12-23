package domain

import (
	"testing"
	"time"
)

func TestParseReminderTime(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int
	}{
		{"midnight", "00:00", 0},
		{"default reminder", "05:30", 330},
		{"late evening", "23:59", 1439},
		{"noon", "12:00", 720},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseReminderTime(tt.raw)
			if err != nil {
				t.Fatalf("ParseReminderTime(%q) error: %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("ParseReminderTime(%q) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseReminderTimeInvalid(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{"missing zero padding", "5:30"},
		{"missing colon", "0530"},
		{"too short", "5:3"},
		{"trailing text", "05:30 "},
		{"hour out of range", "24:00"},
		{"minute out of range", "05:60"},
		{"non-numeric", "ab:cd"},
		{"empty", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := ParseReminderTime(tt.raw); err == nil {
				t.Fatalf("ParseReminderTime(%q) = %d, want error", tt.raw, got)
			}
		})
	}
}

func TestDefaultReminderSettings(t *testing.T) {
	prev := time.Local
	t.Cleanup(func() { time.Local = prev })
	time.Local = mustLoadLocation(t, "Asia/Tokyo")

	// 330 minutes past midnight is 05:30 local.
	want := ReminderSettings{Enabled: false, MinuteOfDay: 330, Timezone: "Asia/Tokyo", Telegram: true}
	got := DefaultReminderSettings()
	if got != want {
		t.Fatalf("DefaultReminderSettings() = %+v, want %+v", got, want)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("defaults must validate: %v", err)
	}
}

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestValidateBounds(t *testing.T) {
	tests := []struct {
		name     string
		settings ReminderSettings
		wantErr  bool
	}{
		{"defaults valid", DefaultReminderSettings(), false},
		{"minute low edge", ReminderSettings{MinuteOfDay: 0, Timezone: "UTC"}, false},
		{"minute high edge", ReminderSettings{MinuteOfDay: 1439, Timezone: "UTC"}, false},
		{"minute too high", ReminderSettings{MinuteOfDay: 1440, Timezone: "UTC"}, true},
		{"minute negative", ReminderSettings{MinuteOfDay: -1, Timezone: "UTC"}, true},
		{"named zone", ReminderSettings{Timezone: "America/St_Johns"}, false},
		{"missing zone", ReminderSettings{}, true},
		{"unknown zone", ReminderSettings{Timezone: "Mars/Olympus"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.settings.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate(%+v) error = %v, wantErr %v", tt.settings, err, tt.wantErr)
			}
		})
	}
}

func TestFormatReminderTime(t *testing.T) {
	for _, tt := range []struct {
		minutes int
		want    string
	}{
		{0, "00:00"},
		{330, "05:30"},
		{1439, "23:59"},
	} {
		if got := FormatReminderTime(tt.minutes); got != tt.want {
			t.Errorf("FormatReminderTime(%d) = %q, want %q", tt.minutes, got, tt.want)
		}
	}
}
