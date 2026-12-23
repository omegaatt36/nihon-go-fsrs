package domain

import "strings"

// The languages the app speaks.
const (
	LocaleEN   = "en"
	LocaleZhTW = "zh-TW"
)

// ResolveLocale maps a language tag, such as a Telegram language_code or a
// stored preference, to a supported locale, matching the app: any zh tag reads
// Traditional Chinese.
func ResolveLocale(tag string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(tag))
	switch {
	case lower == "zh" || strings.HasPrefix(lower, "zh-") || strings.HasPrefix(lower, "zh_"):
		return LocaleZhTW, true
	case lower == "en" || strings.HasPrefix(lower, "en-") || strings.HasPrefix(lower, "en_"):
		return LocaleEN, true
	default:
		return "", false
	}
}
