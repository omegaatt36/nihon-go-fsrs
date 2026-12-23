package telegrambot

import (
	"gopkg.in/telebot.v4"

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
	LoginCode   string
	LoginUsed   string
	CmdStart    string
	CmdOTP      string
	commandLang string
}

// botTexts mirrors the Mini App's locales; English is the fallback.
var botTexts = map[string]botText{
	domain.LocaleEN: {
		OpenButton:  "Start practice 🎌",
		Welcome:     "Hi! Practice Japanese kana, vocabulary and grammar here. Tap the button below to start.",
		TapButton:   "Tap the button below to start practicing.",
		NotAllowed:  "You are not allowed to sign in.",
		OTPCooldown: "Please wait a few seconds before requesting a new sign-in code.",
		OTPFailed:   "Could not create a sign-in code. Please try again.",
		LoginCode:   "Browser sign-in code (valid for 5 minutes, single use):\n\n%s\n\nDo not share this code with anyone.",
		LoginUsed:   "✅ This sign-in code has been used and is no longer valid.",
		CmdStart:    "Open the practice app",
		CmdOTP:      "Get a browser sign-in code",
	},
	domain.LocaleZhTW: {
		OpenButton:  "開始練習 🎌",
		Welcome:     "你好！這裡可以練習日語五十音、單字與文法，按下方按鈕開始吧。",
		TapButton:   "按下方按鈕開始練習。",
		NotAllowed:  "你沒有登入權限。",
		OTPCooldown: "請稍候幾秒再索取新的登入碼。",
		OTPFailed:   "無法產生登入碼，請再試一次。",
		LoginCode:   "瀏覽器登入碼（5 分鐘內有效，僅能使用一次）：\n\n%s\n\n請勿與他人分享此代碼。",
		LoginUsed:   "✅ 此登入碼已使用，無法再次使用。",
		CmdStart:    "開啟練習",
		CmdOTP:      "取得瀏覽器登入碼",
		commandLang: "zh",
	},
}

// textFor returns the strings for tag, or for fallback when tag is not supported.
func textFor(tag, fallback string) botText {
	if locale, ok := domain.ResolveLocale(tag); ok {
		return botTexts[locale]
	}
	if locale, ok := domain.ResolveLocale(fallback); ok {
		return botTexts[locale]
	}
	return botTexts[domain.LocaleEN]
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
