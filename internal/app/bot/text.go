package telegrambot

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"gopkg.in/telebot.v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// botText holds every learner-facing string the bot sends in one locale.
type botText struct {
	OpenButton  string
	Welcome     string
	TapButton   string
	NotAllowed  string
	OTPCooldown string
	OTPFailed   string
	// LoginCode takes the code as its only %s verb.
	LoginCode string
	LoginUsed string
	// Reminder lines each take the number of due drill reviews as their only
	// %d verb. The day picks one, so a daily message does not read the same
	// every time.
	Reminder [4]string
	// ShadowReminder lines each take the number of due shadowing sentences as
	// their only %d verb.
	ShadowReminder [2]string
	// WeekSoFar takes this week's active days as its only %d verb.
	WeekSoFar string
	// WeekOneMore says one more day reaches this week's goal; it has no verb.
	WeekOneMore string
	// WeekReached takes this week's active days as its only %d verb.
	WeekReached string
	// WeekRun takes this week's active days and the weeks in a row that
	// reached the goal, in that order.
	WeekRun     string
	CmdStart    string
	CmdOTP      string
	commandLang string
}

const (
	localeEN   = "en"
	localeZhTW = "zh-TW"
)

// botTexts mirrors the Mini App's locales; English is the fallback.
var botTexts = map[string]botText{
	localeEN: {
		OpenButton:  "Start practice 🎌",
		Welcome:     "Hi! Practice Japanese kana, vocabulary and grammar here. Tap the button below to start.",
		TapButton:   "Tap the button below to start practicing.",
		NotAllowed:  "You are not allowed to sign in.",
		OTPCooldown: "Please wait a few seconds before requesting a new sign-in code.",
		OTPFailed:   "Could not create a sign-in code. Please try again.",
		LoginCode:   "Browser sign-in code (valid for 5 minutes, single use):\n\n%s\n\nDo not share this code with anyone.",
		LoginUsed:   "✅ This sign-in code has been used and is no longer valid.",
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
		CmdStart:    "Open the practice app",
		CmdOTP:      "Get a browser sign-in code",
	},
	localeZhTW: {
		OpenButton:  "開始練習 🎌",
		Welcome:     "你好！這裡可以練習日語五十音、單字與文法，按下方按鈕開始吧。",
		TapButton:   "按下方按鈕開始練習。",
		NotAllowed:  "你沒有登入權限。",
		OTPCooldown: "請稍候幾秒再索取新的登入碼。",
		OTPFailed:   "無法產生登入碼，請再試一次。",
		LoginCode:   "瀏覽器登入碼（5 分鐘內有效，僅能使用一次）：\n\n%s\n\n請勿與他人分享此代碼。",
		LoginUsed:   "✅ 此登入碼已使用，無法再次使用。",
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
		CmdStart:    "開啟練習",
		CmdOTP:      "取得瀏覽器登入碼",
		commandLang: "zh",
	},
}

// resolveLocale maps a Telegram language_code or a stored preference to a
// supported locale, matching the Mini App: any zh tag reads Traditional Chinese.
func resolveLocale(tag string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case lower == "zh" || strings.HasPrefix(lower, "zh-") || strings.HasPrefix(lower, "zh_"):
		return localeZhTW, true
	case lower == "en" || strings.HasPrefix(lower, "en-") || strings.HasPrefix(lower, "en_"):
		return localeEN, true
	default:
		return "", false
	}
}

// textFor returns the strings for tag, or for fallback when tag is not supported.
func textFor(tag, fallback string) botText {
	if locale, ok := resolveLocale(tag); ok {
		return botTexts[locale]
	}
	if locale, ok := resolveLocale(fallback); ok {
		return botTexts[locale]
	}
	return botTexts[localeEN]
}

// senderText picks strings from the Telegram user's app language.
func senderText(c telebot.Context, fallback string) botText {
	if sender := c.Sender(); sender != nil {
		return textFor(sender.LanguageCode, fallback)
	}
	return textFor("", fallback)
}

// commandSets lists the command menu per Telegram language_code; "" is the default list.
func commandSets(withOTP bool) map[string][]telebot.Command {
	sets := make(map[string][]telebot.Command, len(botTexts))
	for _, text := range botTexts {
		commands := []telebot.Command{{Text: "start", Description: text.CmdStart}}
		if withOTP {
			commands = append(commands, telebot.Command{Text: "otp", Description: text.CmdOTP})
		}
		sets[text.commandLang] = commands
	}
	return sets
}

// storedPrefs is what the bot reads from the preferences a learner saved in
// the Mini App.
type storedPrefs struct {
	// Locale is "" when the learner left the language on automatic.
	Locale string
	// Reviews holds the drills Home's review draws from; nil means every drill.
	Reviews map[study.ItemKind]bool
}

// originalReviewKinds are the drills that existed before the adjective drill.
// The Mini App reads a stored review list that holds all of them as "every
// drill", so a drill added later joins it (normalizePrefs in
// frontend/src/lib/settings.ts).
var originalReviewKinds = []study.ItemKind{domain.ItemKana, domain.ItemVocab, domain.ItemVerb, domain.ItemParticle, domain.ItemCloze}

// readPrefs reads a learner's saved preferences; a learner who never saved
// any, or whose saved preferences cannot be read, gets the defaults.
func readPrefs(ctx context.Context, store domain.LearnerPreferencesStore, userID int64) storedPrefs {
	if store == nil {
		return storedPrefs{}
	}
	prefs, found, err := store.LearnerPreferences(ctx, userID)
	if err != nil || !found || len(prefs.Prefs) == 0 {
		return storedPrefs{}
	}
	var parsed struct {
		Locale      string           `json:"locale"`
		ReviewKinds []study.ItemKind `json:"reviewKinds"`
	}
	if json.Unmarshal(prefs.Prefs, &parsed) != nil {
		return storedPrefs{}
	}
	out := storedPrefs{Locale: parsed.Locale}
	if parsed.ReviewKinds == nil {
		return out
	}
	out.Reviews = make(map[study.ItemKind]bool, len(parsed.ReviewKinds))
	for _, kind := range parsed.ReviewKinds {
		out.Reviews[kind] = true
	}
	if !slices.ContainsFunc(originalReviewKinds, func(kind study.ItemKind) bool { return !out.Reviews[kind] }) {
		return storedPrefs{Locale: parsed.Locale}
	}
	return out
}
