package learner

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ReminderSettings say when to remind a learner, in their own time zone.
type ReminderSettings struct {
	Enabled bool
	// MinuteOfDay counts from midnight.
	MinuteOfDay int
	Timezone    string
	Telegram    bool
}

func DefaultReminderSettings() ReminderSettings {
	return ReminderSettings{Enabled: false, MinuteOfDay: 330, Timezone: study.DefaultTimezone(), Telegram: true}
}

type ReminderSettingsStore interface {
	Get(ctx context.Context, userID int64) (ReminderSettings, error)
	Save(ctx context.Context, userID int64, settings ReminderSettings) error
}

func (s ReminderSettings) Validate() error {
	if s.MinuteOfDay < 0 || s.MinuteOfDay > 23*60+59 {
		return fmt.Errorf("minute of day %d out of range 0..1439", s.MinuteOfDay)
	}
	if _, err := study.ParseTimezone(s.Timezone); err != nil {
		return err
	}
	return nil
}

// ParseReminderTime reads a time like 05:30 as a minute of the day.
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

// FormatReminderTime is the reverse of ParseReminderTime.
func FormatReminderTime(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}
