package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
)

type summaryEntryView struct {
	Label     string
	RetryHref string
}

type summaryView struct {
	Correct    int
	Total      int
	Missed     []summaryEntryView
	AgainHref  string
	Check      *lessonCheckResultView `json:",omitempty"`
	Gains      *summaryGainsView      `json:",omitempty"`
	Milestones []milestoneView        `json:",omitempty"`
}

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

	v := summaryView{
		Correct:   correct,
		Total:     total,
		Missed:    h.summaryMissedEntries(r, h.loadDrillInputs(r, userID)),
		AgainHref: h.summaryAgainHref(r),
	}
	if check, ok := h.lessonCheckResult(r, userID); ok {
		v.Check = check
		v.Correct, v.Total = check.Correct, check.Total
	}
	now := time.Now()
	v.Milestones = h.reachMilestones(r.Context(), userID, now)
	if since, ok := roundStart(r, now); ok && h.scheduler != nil {
		gains, err := h.summaryGains(r.Context(), userID, since)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load what the round added", "error", err)
		} else {
			v.Gains = &gains
		}
	}
	if err := h.render(w, r, "summary", v); err != nil {
		slog.ErrorContext(r.Context(), "failed to render summary", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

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
		kind := h.defaultDrill().Kind
		if i < len(kinds) && kinds[i] != "" {
			kind = study.ItemKind(kinds[i])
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
			Label:     h.localReviewLabel(r, kind, key),
			RetryHref: h.reviewRetryHref(kind, key, direction, inputs.typed(kind, direction)),
		})
	}
	return entries
}

func (h *Handler) summaryAgainHref(r *http.Request) string {
	switch r.PostFormValue("kind") {
	case "due":
		only, _ := h.parseOnly(r.PostForm["only"])
		return webpart.DueNextHref(only...)
	case "checkpoint":
		course, _ := strconv.ParseInt(r.PostFormValue("course"), 10, 64)
		lesson, _ := strconv.Atoi(r.PostFormValue("lesson"))
		return lessonCheckHref(course, lesson, time.Time{})
	case "mistakes":
		return mistakesHref(time.Time{})
	}
	d, ok := h.drillFor(r.PostFormValue("kind"))
	if !ok {
		d = h.defaultDrill()
	}
	r.PostForm.Del("plan")
	return d.AgainHref(r)
}
