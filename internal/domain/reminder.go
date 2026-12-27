package domain

import (
	"context"
	"fmt"
)

type ReminderSettings struct {
	Enabled     bool
	MinuteOfDay int
	Timezone    string
	Telegram    bool
}

func DefaultReminderSettings() ReminderSettings {
	return ReminderSettings{Enabled: false, MinuteOfDay: 330, Timezone: DefaultTimezone(), Telegram: true}
}

type ReminderSettingsStore interface {
	Get(ctx context.Context, userID int64) (ReminderSettings, error)
	Save(ctx context.Context, userID int64, settings ReminderSettings) error
}

func (s ReminderSettings) Validate() error {
	if s.MinuteOfDay < 0 || s.MinuteOfDay > 23*60+59 {
		return fmt.Errorf("minute of day %d out of range 0..1439", s.MinuteOfDay)
	}
	if _, err := ParseTimezone(s.Timezone); err != nil {
		return err
	}
	return nil
}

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

func parseTwoDigits(s string) (int, error) {
	if len(s) != 2 || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, fmt.Errorf("%q is not two digits", s)
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), nil
}

func FormatReminderTime(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}
