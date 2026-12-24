package webapp

import (
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// tutor returns the AI instructions for the request's learner language.
func (h *Handler) tutor(r *http.Request) domain.TutorInstructions {
	return h.language.TutorFor(webpart.RequestLocale(r))
}

func localeText(r *http.Request, en, zh string) string { return webpart.LocaleText(r, en, zh) }

func renderUserError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	webpart.RenderUserError(w, r, status, msg)
}
