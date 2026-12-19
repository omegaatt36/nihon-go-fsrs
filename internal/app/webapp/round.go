package webapp

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// roundMaxAge bounds how far back a fixed round's start may lie. An older or
// future start begins a new round, so a stale link never counts answers
// given for something else.
const roundMaxAge = 24 * time.Hour

// parseRoundStart reads when a fixed round started from its "since"
// parameter. A start that is missing, older than roundMaxAge or in the future
// becomes now.
func parseRoundStart(v url.Values, now time.Time) time.Time {
	since := now
	if sec, err := strconv.ParseInt(v.Get("since"), 10, 64); err == nil {
		if t := time.Unix(sec, 0); !t.After(now) && now.Sub(t) <= roundMaxAge {
			since = t
		}
	}
	return since.Truncate(time.Second)
}

// setRoundStart adds a round's start to params; a zero start leaves it to
// the round's first question.
func setRoundStart(params url.Values, since time.Time) {
	if !since.IsZero() {
		params.Set("since", strconv.FormatInt(since.Unix(), 10))
	}
}

// roundItem names one item a fixed round asks, whatever the direction.
type roundItem struct {
	kind domain.ItemKind
	key  string
}

// answeredItems collects the items answers name.
func answeredItems(answers []domain.AnswerRecord) map[roundItem]bool {
	out := make(map[roundItem]bool, len(answers))
	for _, a := range answers {
		out[roundItem{a.ItemKind, a.ItemKey}] = true
	}
	return out
}

// roundTotalHeader carries the number of questions in a fixed round, such as
// a lesson check, with each of its questions.
const roundTotalHeader = "X-Nihongo-Round-Total"

// askNextUnanswered asks the first of items with no answer since since,
// through prepare when it is set, so a direction is worked out only for the
// item asked. Once limit of the items are answered, or none is left, it
// renders the queue's empty state, which ends the round on the client.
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
	// The question views belong to each drill, so the round's length travels
	// as a header the web app reads to show how far through the round it is.
	w.Header().Set(roundTotalHeader, strconv.Itoa(min(len(items), limit)))
	item := items[next]
	if prepare != nil {
		item = prepare(item)
	}
	h.renderItemQuestion(w, r, userID, item, nextHref, false)
}
