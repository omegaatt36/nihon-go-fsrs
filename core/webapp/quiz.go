package webapp

import "net/http"

func (h *Handler) handleQuiz(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	if d, ok := h.drillFor(kind); ok {
		d.Quiz(w, r, userID)
		return
	}
	switch kind {
	case "due":
		h.handleDueQuiz(w, r, userID)
		return
	case "checkpoint":
		h.handleLessonCheckQuiz(w, r, userID)
		return
	case "mistakes":
		h.handleMistakesQuiz(w, r, userID)
		return
	}
	h.defaultDrill().Quiz(w, r, userID)
}

func (h *Handler) handleAnswer(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}

	fromDueQueue := r.PostFormValue("due") != ""

	kind := r.PostFormValue("kind")
	if d, ok := h.drillFor(kind); ok {
		d.Answer(w, r, userID, fromDueQueue)
		return
	}
	renderError(w, r, http.StatusBadRequest, "unknown kind")
}
