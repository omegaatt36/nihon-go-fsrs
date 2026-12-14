package webapp

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Session-scoped miss row; drops reviewEntryView's all-time Correct and Wrong counters.
type summaryEntryView struct {
	Label     string
	RetryHref string
}

type summaryView struct {
	Correct   int
	Total     int
	Missed    []summaryEntryView
	AgainHref string
}

// handleSummary renders the end-of-session report from one POST. Sessions hold no
// server-side state; the client posts the finished tally and nothing is stored.
func (h *Handler) handleSummary(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}

	correct, _ := strconv.Atoi(r.PostFormValue("correct"))
	total, _ := strconv.Atoi(r.PostFormValue("total"))

	if err := h.render(w, r, "summary", summaryView{
		Correct:   correct,
		Total:     total,
		Missed:    h.summaryMissedEntries(r, h.loadDrillInputs(r, userID)),
		AgainHref: summaryAgainHref(r),
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render summary", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// summaryMissedEntries converts the parallel miss_* form fields into retry rows. A truncated
// or hand-crafted POST degrades to default kind and direction rather than dropping the entry.
func (h *Handler) summaryMissedEntries(r *http.Request, inputs drillInputs) []summaryEntryView {
	kinds := r.PostForm["miss_kind"]
	keys := r.PostForm["miss_key"]
	directions := r.PostForm["miss_direction"]

	entries := make([]summaryEntryView, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for i, key := range keys {
		if key == "" {
			continue
		}
		kind := domain.ItemKana
		if i < len(kinds) && kinds[i] != "" {
			kind = domain.ItemKind(kinds[i])
		}
		var direction string
		if i < len(directions) {
			direction = directions[i]
		}
		id := string(kind) + "\x00" + key + "\x00" + direction
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		entries = append(entries, summaryEntryView{
			Label:     h.reviewLabel(kind, key),
			RetryHref: reviewRetryHref(kind, key, direction, inputs.typed(kind, direction)),
		})
	}
	return entries
}

// summaryAgainHref reuses the drills' next-question builders; a session is only a bounded run
// of that same request. kind comes from the last answered question, never the settings drawer.
func summaryAgainHref(r *http.Request) string {
	switch r.PostFormValue("kind") {
	case "vocab":
		direction := domain.WordDirection(r.PostFormValue("direction")).Default()
		set := domain.WordSet(r.PostFormValue("set"))
		input := InputMode(r.PostFormValue("input"))
		scope, scoped := parseCourseScope(r.PostForm)
		return vocabNextHref(direction, set, input, vocabTypeSupported(direction)) + scopeQuery(scope, scoped)
	case "verb":
		form := domain.VerbForm(r.PostFormValue("form")).Default()
		set := domain.WordSet(r.PostFormValue("set"))
		return verbNextHref(form, set)
	case "adjective":
		form := domain.AdjForm(r.PostFormValue("form")).Default()
		set := domain.WordSet(r.PostFormValue("set"))
		return adjectiveNextHref(form, set)
	case "particle":
		set := domain.WordSet(r.PostFormValue("set"))
		if !set.Valid() {
			set = domain.SetAllWords
		}
		return particleNextHref(set)
	case "cloze":
		set := domain.WordSet(r.PostFormValue("set"))
		if !set.Valid() {
			set = domain.SetAllWords
		}
		return clozeNextHref(set, InputMode(r.PostFormValue("input")))
	case "sentence":
		scope, scoped := parseCourseScope(r.PostForm)
		return sentenceNextHref(scope, scoped)
	case "grammar":
		scope, scoped := parseCourseScope(r.PostForm)
		return grammarNextHref(scope, scoped)
	case "order":
		scope, scoped := parseCourseScope(r.PostForm)
		return orderNextHref(scope, scoped)
	case "counter":
		return counterNextHref(counterGroupOf(r.PostFormValue("group")))
	case "kanji":
		return kanjiNextHref(domain.KanjiDirection(r.PostFormValue("direction")).Default(), kanjiSetOf(r.PostFormValue("set")))
	case "due":
		only, _ := parseOnly(r.PostForm["only"])
		return dueNextHref(only...)
	default:
		mode := domain.Mode(r.PostFormValue("mode"))
		if !mode.Valid() {
			mode = domain.ModeHiragana
		}
		direction := domain.Direction(r.PostFormValue("direction"))
		if !direction.Valid() {
			direction = domain.DirectionForward
		}
		set := domain.KanaSet(r.PostFormValue("set"))
		if !set.Valid() {
			set = domain.SetAll
		}
		input := InputMode(r.PostFormValue("input"))
		return kanaNextHref(mode, direction, set, input)
	}
}
