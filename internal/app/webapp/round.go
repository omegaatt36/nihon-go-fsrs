package webapp

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

const roundMaxAge = 24 * time.Hour

func parseRoundStart(v url.Values, now time.Time) time.Time {
	since := now
	if sec, err := strconv.ParseInt(v.Get("since"), 10, 64); err == nil {
		if t := time.Unix(sec, 0); !t.After(now) && now.Sub(t) <= roundMaxAge {
			since = t
		}
	}
	return since.Truncate(time.Second)
}

func setRoundStart(params url.Values, since time.Time) {
	if !since.IsZero() {
		params.Set("since", strconv.FormatInt(since.Unix(), 10))
	}
}

type roundItem struct {
	kind study.ItemKind
	key  string
}

func answeredItems(answers []study.AnswerRecord) map[roundItem]bool {
	out := make(map[roundItem]bool, len(answers))
	for _, a := range answers {
		out[roundItem{a.ItemKind, a.ItemKey}] = true
	}
	return out
}

const roundTotalHeader = "X-Nihongo-Round-Total"

func (h *Handler) askNextUnanswered(w http.ResponseWriter, r *http.Request, userID int64, items []practice.DueItem, since time.Time, limit int, nextHref string, prepare func(practice.DueItem) practice.DueItem) {
	answers, err := h.scheduler.AnswersSince(r.Context(), userID, since)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load the answers of a round", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	answered := answeredItems(answers)
	done, next := 0, -1
	for i, it := range items {
		if answered[roundItem{it.Kind, it.ItemKey}] {
			done++
		} else if next < 0 {
			next = i
		}
	}
	if next < 0 || done >= limit {
		h.renderDueUnavailable(w, r)
		return
	}
	w.Header().Set(roundTotalHeader, strconv.Itoa(min(len(items), limit)))
	item := items[next]
	if prepare != nil {
		item = prepare(item)
	}
	h.renderItemQuestion(w, r, userID, item, nextHref, false)
}
