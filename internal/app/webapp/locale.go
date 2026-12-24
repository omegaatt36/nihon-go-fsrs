package webapp

import (
	"encoding/json"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// tutor returns the AI instructions for the request's learner language.
func (h *Handler) tutor(r *http.Request) domain.TutorInstructions {
	return h.language.TutorFor(webpart.RequestLocale(r))
}

func localeText(r *http.Request, en, zh string) string {
	if webpart.RequestLocale(r) == "en" {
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
