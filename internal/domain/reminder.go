package domain

import (
	"context"
	"fmt"
)

// ReminderSettings is one user's per-user reminder preferences.
// It lives in domain because both the webapp settings page and the bot
// reminder loop consume it.
type ReminderSettings struct {
	// Enabled reports whether the user receives daily reminders. An absent
	// persisted row means disabled.
	Enabled bool
	// MinuteOfDay is the reminder time as minutes since local midnight (0–1439).
	MinuteOfDay int
	// Timezone is the user's IANA zone name (e.g. "Asia/Taipei"), so daylight
	// saving is followed without the user touching the setting.
	Timezone string
	// Telegram also sends the reminder over the Telegram bot, if this server
	// runs one. Browser notifications are chosen on each device instead.
	Telegram bool
}

// DefaultReminderSettings are the settings assumed for a user with no stored
// row: reminders off, 05:30, in the process time zone, over Telegram. It is a function because
// that zone is only known once the binary has started.
func DefaultReminderSettings() ReminderSettings {
	return ReminderSettings{Enabled: false, MinuteOfDay: 330, Timezone: DefaultTimezone(), Telegram: true}
}

// ReminderSettingsStore persists per-user reminder settings.
type ReminderSettingsStore interface {
	// Get returns the user's settings; a user with no stored row yields
	// DefaultReminderSettings (which is disabled).
	Get(ctx context.Context, userID int64) (ReminderSettings, error)
	// Save persists the user's settings, replacing any prior row.
	Save(ctx context.Context, userID int64, settings ReminderSettings) error
}

// Validate rejects settings outside the ranges the reminder loop and web form
// can represent; a rejected submission leaves the persisted row untouched.
func (s ReminderSettings) Validate() error {
	if s.MinuteOfDay < 0 || s.MinuteOfDay > 23*60+59 {
		return fmt.Errorf("minute of day %d out of range 0..1439", s.MinuteOfDay)
	}
	if _, err := ParseTimezone(s.Timezone); err != nil {
		return err
	}
	return nil
}

// ParseReminderTime parses a strict zero-padded HH:MM local time into minutes
// since midnight. Forms like "5:30" are rejected on purpose: the web form
// shows an HH:MM placeholder and a lax parse would silently accept typos.
func ParseReminderTime(raw string) (int, error) {
	if len(raw) != 5 || raw[2] != ':' {
		return 0, fmt.Errorf("reminder time %q must be zero-padded HH:MM", raw)
	}
	hour, err := parseTwoDigits(raw[:2])
	if err != nil || hour > 23 {
		return 0, fmt.Errorf("reminder time %q has invalid hour", raw)
	}
	minute, err := parseTwoDigits(raw[3:])
	if err != nil || minute > 59 {
		return 0, fmt.Errorf("reminder time %q has invalid minute", raw)
	}
	return hour*60 + minute, nil
}

// parseTwoDigits parses exactly two ASCII digits.
func parseTwoDigits(s string) (int, error) {
	if len(s) != 2 || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, fmt.Errorf("%q is not two digits", s)
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), nil
}

// FormatReminderTime renders minutes since midnight as zero-padded HH:MM,
// the one form ParseReminderTime accepts back.
func FormatReminderTime(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}
