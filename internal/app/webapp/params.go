package webapp

import (
	"log/slog"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type paramsView struct {
	Kind  domain.ItemKind
	Title string
}

// An unknown kind falls back to kana; only a stale or hand-typed URL reaches that path.
func (h *Handler) handleParams(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}

	kind := domain.ItemKind(r.URL.Query().Get("kind"))
	switch kind {
	case domain.ItemVocab:
		if h.wordQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "vocabulary quiz not configured")
			return
		}
	case domain.ItemVerb:
		if h.verbQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "verb quiz not configured")
			return
		}
	case domain.ItemAdjective:
		if h.adjectiveQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "adjective quiz not configured")
			return
		}
	case domain.ItemParticle:
		if h.particleQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "particle quiz not configured")
			return
		}
	case domain.ItemCloze:
		if h.clozeQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "cloze quiz not configured")
			return
		}
	case domain.ItemGrammar:
		// Textbook-free grammar needs no course store.
		if len(h.catalog.OpenGrammarDrill("")) == 0 && !h.coursesEnabled(w, r) {
			return
		}
	case domain.ItemSentence, domain.ItemOrder:
		if !h.coursesEnabled(w, r) {
			return
		}
	case domain.ItemCounter:
		// Built from a static table, so always available.
	case domain.ItemKanji:
		if h.kanjiQuiz == nil {
			renderError(w, r, http.StatusNotImplemented, "kanji quiz not configured")
			return
		}
	default:
		kind = domain.ItemKana
	}

	if err := h.render(w, r, "params", paramsView{Kind: kind, Title: kindTitle(kind)}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render params", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// Preferences live in browser localStorage rather than server state.
func (h *Handler) handlePreferences(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}

	if err := h.render(w, r, "preferences", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render preferences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
