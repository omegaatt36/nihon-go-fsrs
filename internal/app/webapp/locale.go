package webapp

import (
	"encoding/json"
	"net/http"
	"strings"
)

func requestLocale(r *http.Request) string {
	if r != nil && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Nihongo-Locale")), "en") {
		return "en"
	}
	return "zh-TW"
}

func localeText(r *http.Request, en, zh string) string {
	if requestLocale(r) == "en" {
		return en
	}
	return zh
}

func renderUserError(w http.ResponseWriter, _ *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg, "user_facing": true})
}
