package webapp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type learnerPreferencesView struct {
	Settings json.RawMessage
	Prefs    json.RawMessage
}

type drillInputs struct {
	drills map[study.ItemKind]webpart.Drill
	modes  map[study.ItemKind]webpart.InputMode
}

func (i drillInputs) typed(kind study.ItemKind, direction string) bool {
	d, ok := i.drills[kind]
	return ok && d.Typable != nil && i.modes[kind] == webpart.InputType && d.Typable(direction)
}

func (h *Handler) loadDrillInputs(r *http.Request, userID int64) drillInputs {
	if h.preferences == nil {
		return drillInputs{}
	}
	prefs, found, err := h.preferences.LearnerPreferences(r.Context(), userID)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load learner preferences", "user_id", userID, "error", err)
		return drillInputs{}
	}
	if !found {
		return drillInputs{}
	}
	var settings map[study.ItemKind]struct {
		Input string `json:"input"`
	}
	if err := json.Unmarshal(prefs.Settings, &settings); err != nil {
		slog.WarnContext(r.Context(), "malformed learner settings", "user_id", userID, "error", err)
		return drillInputs{}
	}
	inputs := drillInputs{drills: h.drills, modes: map[study.ItemKind]webpart.InputMode{}}
	for kind, d := range h.drills {
		if d.Typable != nil {
			inputs.modes[kind] = storedInputMode(settings[kind].Input)
		}
	}
	return inputs
}

func storedInputMode(raw string) webpart.InputMode {
	if raw == string(webpart.InputType) {
		return webpart.InputType
	}
	return webpart.InputChoice
}

func (h *Handler) handleLearnerPreferencesSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	// why: cookies are shared across tabs; an offline queue must not follow a cookie another tab's sign-in changed into a different account
	if account := r.Header.Get("X-Nihongo-Account"); account != "" && account != strconv.FormatInt(userID, 10) {
		renderError(w, r, http.StatusConflict, "account changed; sign in again before syncing")
		return
	}
	if h.preferences == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var body struct {
		Settings json.RawMessage `json:"settings"`
		Prefs    json.RawMessage `json:"prefs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		renderError(w, r, http.StatusBadRequest, "invalid preferences")
		return
	}
	if !validPreferenceBlob(body.Settings) || !validPreferenceBlob(body.Prefs) {
		renderError(w, r, http.StatusBadRequest, "invalid preferences")
		return
	}
	if err := h.preferences.SaveLearnerPreferences(r.Context(), userID, domain.LearnerPreferences{
		Settings: body.Settings,
		Prefs:    body.Prefs,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to save learner preferences", "user_id", userID, "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to save preferences")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validPreferenceBlob(raw json.RawMessage) bool {
	return len(raw) > 0 && raw[0] == '{' && json.Valid(raw)
}
