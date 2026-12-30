package reminder

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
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

type prefsStub map[int64]string

func (p prefsStub) LearnerPreferences(_ context.Context, userID int64) (learner.Preferences, bool, error) {
	locale, ok := p[userID]
	if !ok {
		return learner.Preferences{}, false, nil
	}
	raw, err := json.Marshal(map[string]string{"locale": locale})
	if err != nil {
		return learner.Preferences{}, false, err
	}
	return learner.Preferences{Prefs: raw}, true, nil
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
		{"chosen in settings", prefsStub{1: "zh-TW"}, "en", domain.LocaleZhTW},
		{"automatic uses the default", prefsStub{1: ""}, "zh-TW", domain.LocaleZhTW},
		{"no preferences and no default", prefsStub{}, "", domain.LocaleEN},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counter := &counterStub{counts: map[int64]map[study.ItemKind]int{1: {domain.ItemKana: 3}}}
			sender := &senderStub{}
			deps := testDeps([]int64{1}, counter, sender, newDedupFake(), now)
			deps.Preferences = tt.prefs
			deps.DefaultLocale = tt.defaultLocale
			if err := runOnce(context.Background(), deps, now); err != nil {
				t.Fatalf("runOnce: %v", err)
			}
			want := reminderMessage(texts[tt.want], 3, 0, now, study.WeekStreak{}, now)
			if sender.sent[1] != want {
				t.Errorf("reminder = %q, want %q", sender.sent[1], want)
			}
		})
	}
}
