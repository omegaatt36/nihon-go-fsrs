package reminder

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type messages struct {
	OpenButton     string
	Reminder       [4]string
	ShadowReminder [2]string
	WeekSoFar      string
	WeekOneMore    string
	WeekReached    string
	WeekRun        string
}

var texts = map[string]messages{
	domain.LocaleEN: {
		OpenButton: "Start practice 🎌",
		Reminder: [4]string{
			"🍵 %d cards are waiting for you, about one cup of tea's worth.",
			"🐣 %d reviews today. Catch them while the memory is still warm.",
			"🎯 %d items are due. A few minutes now keeps them with you for longer.",
			"🌸 Today's %d reviews are ready. Come and say hi.",
		},
		ShadowReminder: [2]string{
			"🎧 %d sentences are ready to shadow. Read along out loud with them.",
			"🗣️ %d sentences want to hear your voice today.",
		},
		WeekSoFar:   "This week so far: %d/7 days.",
		WeekOneMore: "One more day makes this week's 5.",
		WeekReached: "%d days this week, so the week's goal is already reached 🎉",
		WeekRun:     "%d days this week, and %d weeks in a row on goal 🔥",
	},
	domain.LocaleZhTW: {
		OpenButton: "開始練習 🎌",
		Reminder: [4]string{
			"🍵 有 %d 張卡片在等你，大概一杯茶的時間就能清完。",
			"🐣 今天有 %d 題複習，趁記憶還熱熱的來一輪吧。",
			"🎯 %d 題到期了，現在花幾分鐘，它們就會記得更久。",
			"🌸 今天的 %d 題複習準備好囉，來打個招呼吧。",
		},
		ShadowReminder: [2]string{
			"🎧 有 %d 句可以跟讀了，跟著唸出聲吧。",
			"🗣️ 今天有 %d 句想聽聽你的聲音。",
		},
		WeekSoFar:   "本週目前 %d/7 天。",
		WeekOneMore: "再練一天，本週就湊滿 5 天。",
		WeekReached: "本週已經練了 %d 天，週目標達成 🎉",
		WeekRun:     "本週已經練了 %d 天，連續 %d 週達標 🔥",
	},
}

func textFor(tag, fallback string) messages {
	if locale, ok := domain.ResolveLocale(tag); ok {
		return texts[locale]
	}
	if locale, ok := domain.ResolveLocale(fallback); ok {
		return texts[locale]
	}
	return texts[domain.LocaleEN]
}

type storedPrefs struct {
	Locale     string
	ReviewOff  map[study.ItemKind]bool
	ReviewOnly map[study.ItemKind]bool
}

func (p storedPrefs) reviews(kind study.ItemKind) bool {
	return !p.ReviewOff[kind] && (p.ReviewOnly == nil || p.ReviewOnly[kind])
}

var originalReviewKinds = []study.ItemKind{domain.ItemKana, domain.ItemVocab, domain.ItemVerb, domain.ItemParticle, domain.ItemCloze}

// why: which drills are left out must match storedReviewOff in frontend/src/lib/settings.ts, or reminder counts differ from Home's
func readPrefs(ctx context.Context, store learner.PreferencesStore, userID int64) storedPrefs {
	if store == nil {
		return storedPrefs{}
	}
	prefs, found, err := store.LearnerPreferences(ctx, userID)
	if err != nil || !found || len(prefs.Prefs) == 0 {
		return storedPrefs{}
	}
	var parsed struct {
		Locale      string           `json:"locale"`
		ReviewOff   []study.ItemKind `json:"reviewOff"`
		ReviewKinds []study.ItemKind `json:"reviewKinds"`
	}
	if json.Unmarshal(prefs.Prefs, &parsed) != nil {
		return storedPrefs{}
	}
	out := storedPrefs{Locale: parsed.Locale}
	switch {
	case parsed.ReviewOff != nil:
		out.ReviewOff = kindSet(parsed.ReviewOff)
	case parsed.ReviewKinds != nil:
		listed := kindSet(parsed.ReviewKinds)
		if slices.ContainsFunc(originalReviewKinds, func(kind study.ItemKind) bool { return !listed[kind] }) {
			out.ReviewOnly = listed
		}
	}
	return out
}

func kindSet(kinds []study.ItemKind) map[study.ItemKind]bool {
	set := make(map[study.ItemKind]bool, len(kinds))
	for _, kind := range kinds {
		set[kind] = true
	}
	return set
}
