package remindertext

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/reminder"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func TestTextsAreComplete(t *testing.T) {
	for locale, text := range texts {
		if strings.TrimSpace(text.OpenButton) == "" || strings.TrimSpace(text.WeekOneMore) == "" {
			t.Errorf("%s has an empty string: %+v", locale, text)
		}
		verbs := map[string]int{"WeekSoFar": 1, "WeekReached": 1, "WeekRun": 2}
		values := map[string]string{"WeekSoFar": text.WeekSoFar, "WeekReached": text.WeekReached, "WeekRun": text.WeekRun}
		for i, line := range text.Reminder {
			name := fmt.Sprintf("Reminder[%d]", i)
			verbs[name], values[name] = 1, line
		}
		for i, line := range text.ShadowReminder {
			name := fmt.Sprintf("ShadowReminder[%d]", i)
			verbs[name], values[name] = 1, line
		}
		for name, want := range verbs {
			if got := strings.Count(values[name], "%d"); got != want || strings.TrimSpace(values[name]) == "" {
				t.Errorf("%s %s must hold %d %%d verbs: %q", locale, name, want, values[name])
			}
		}
	}
}

type prefsStub string

func (p prefsStub) LearnerPreferences(context.Context, int64) (learner.Preferences, bool, error) {
	return learner.Preferences{Prefs: []byte(p)}, p != "", nil
}

func (prefsStub) SaveLearnerPreferences(context.Context, int64, learner.Preferences) error {
	return nil
}

func TestReminderUsesLearnerLanguage(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		prefs         prefsStub
		defaultLocale string
		want          string
	}{
		{"chosen in settings", `{"locale":"zh-TW"}`, "en", language.LocaleZhTW},
		{"automatic uses the default", `{"locale":""}`, "zh-TW", language.LocaleZhTW},
		{"no preferences and no default", "", "", language.LocaleEN},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := Writer{Preferences: tt.prefs, DefaultLocale: tt.defaultLocale}
			got, _ := w.WriteReminder(t.Context(), 1, map[study.ItemKind]int{"kana": 3}, now)
			want := reminder.Message{Text: reminderMessage(texts[tt.want], 3, 0, study.WeekStreak{}, now), Button: texts[tt.want].OpenButton, Due: 3}
			if got != want {
				t.Errorf("reminder = %+v, want %+v", got, want)
			}
		})
	}
}
