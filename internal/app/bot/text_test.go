package telegrambot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestTextFor(t *testing.T) {
	tests := []struct {
		name     string
		tag      string
		fallback string
		want     string
	}{
		{"telegram zh-hant", "zh-hant", "", localeZhTW},
		{"telegram plain zh", "zh", "", localeZhTW},
		{"telegram en-US", "en-US", "zh-TW", localeEN},
		{"unsupported uses fallback", "ja", "zh-TW", localeZhTW},
		{"unsupported without fallback is English", "ja", "", localeEN},
		{"stored preference", "zh-TW", "en", localeZhTW},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := textFor(tt.tag, tt.fallback); got != botTexts[tt.want] {
				t.Errorf("textFor(%q, %q).Welcome = %q, want %q", tt.tag, tt.fallback, got.Welcome, botTexts[tt.want].Welcome)
			}
		})
	}
}

func TestBotTextsAreComplete(t *testing.T) {
	for locale, text := range botTexts {
		fields := map[string]string{
			"OpenButton": text.OpenButton, "Welcome": text.Welcome, "TapButton": text.TapButton,
			"NotAllowed": text.NotAllowed, "OTPCooldown": text.OTPCooldown, "OTPFailed": text.OTPFailed,
			"LoginCode": text.LoginCode, "LoginUsed": text.LoginUsed, "CmdStart": text.CmdStart, "CmdOTP": text.CmdOTP,
			"WeekOneMore": text.WeekOneMore,
		}
		for name, value := range fields {
			if strings.TrimSpace(value) == "" {
				t.Errorf("%s %s is empty", locale, name)
			}
		}
		if strings.Count(text.LoginCode, "%s") != 1 {
			t.Errorf("%s LoginCode must hold one %%s verb: %q", locale, text.LoginCode)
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

func TestCommandSets(t *testing.T) {
	tests := []struct {
		name     string
		withOTP  bool
		wantCmds []string
	}{
		{"with sign-in codes", true, []string{"start", "otp"}},
		{"without sign-in codes", false, []string{"start"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sets := commandSets(tt.withOTP)
			for _, lang := range []string{"", "zh"} {
				commands, ok := sets[lang]
				if !ok {
					t.Fatalf("no command list for language %q", lang)
				}
				var got []string
				for _, c := range commands {
					got = append(got, c.Text)
					if c.Description == "" {
						t.Errorf("language %q command %q has no description", lang, c.Text)
					}
				}
				if strings.Join(got, ",") != strings.Join(tt.wantCmds, ",") {
					t.Errorf("language %q commands = %v, want %v", lang, got, tt.wantCmds)
				}
			}
		})
	}
}

type prefsStub map[int64]string

func (p prefsStub) LearnerPreferences(_ context.Context, userID int64) (domain.LearnerPreferences, bool, error) {
	locale, ok := p[userID]
	if !ok {
		return domain.LearnerPreferences{}, false, nil
	}
	raw, err := json.Marshal(map[string]string{"locale": locale})
	if err != nil {
		return domain.LearnerPreferences{}, false, err
	}
	return domain.LearnerPreferences{Prefs: raw}, true, nil
}

func (prefsStub) SaveLearnerPreferences(context.Context, int64, domain.LearnerPreferences) error {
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
		{"chosen in settings", prefsStub{1: "zh-TW"}, "en", localeZhTW},
		{"automatic uses the default", prefsStub{1: ""}, "zh-TW", localeZhTW},
		{"no preferences and no default", prefsStub{}, "", localeEN},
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
			want := reminderMessage(botTexts[tt.want], 3, 0, now, domain.WeekStreak{}, now)
			if sender.sent[1] != want {
				t.Errorf("reminder = %q, want %q", sender.sent[1], want)
			}
		})
	}
}
