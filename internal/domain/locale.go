package domain

import "strings"

const (
	LocaleEN   = "en"
	LocaleZhTW = "zh-TW"
)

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
