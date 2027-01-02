package language

import "strings"

const (
	LocaleEN   = "en"
	LocaleZhTW = "zh-TW"
)

// ResolveLocale finds the interface language for a language tag such as "zh-Hant". It reports
// false for a tag of any other language.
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
