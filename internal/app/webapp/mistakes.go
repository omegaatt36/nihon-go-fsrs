package webapp

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// mistakesRoundSize is how many items one practice round of the mistakes
// notebook asks.
const mistakesRoundSize = 10

// mistakesHref starts a practice round of the mistakes notebook; the first
// question adds when it started, which the rest of the round keeps.
func mistakesHref(since time.Time) string {
	params := url.Values{"kind": {"mistakes"}}
	setRoundStart(params, since)
	return "/ui/quiz?" + params.Encode()
}

// mistakes is what the notebook holds: the corrections the learner saved,
// newest first, and their most-missed items by drill.
type mistakes struct {
	corrections []domain.Correction
	missed      map[study.ItemKind][]study.Progress
}

// loadMistakes reads the notebook for the drills in kinds. A failed read
// leaves its part out rather than failing the page or the round.
func (h *Handler) loadMistakes(ctx context.Context, userID int64, kinds []study.ItemKind) mistakes {
	m := mistakes{missed: make(map[study.ItemKind][]study.Progress, len(kinds))}
	if h.corrections != nil {
		saved, err := h.corrections.Corrections(ctx, userID)
		if err != nil {
			slog.WarnContext(ctx, "failed to load corrections", "error", err)
		}
		slices.Reverse(saved)
		m.corrections = saved
	}
	for _, kind := range kinds {
		rows, err := h.scheduler.MostMissed(ctx, userID, kind, reviewMissedLimit)
		if err != nil {
			slog.WarnContext(ctx, "failed to load most-missed items", "error", err, "kind", kind)
			continue
		}
		m.missed[kind] = rows
	}
	return m
}

// round orders the notebook into a practice round: corrections and missed
// items take turns, so a round mixes both, and missed items of every drill
// come most-missed first. Items the learner marked known, or that no drill
// can ask now, are left out.
func (m mistakes) round(resolves func(practice.DueItem) bool, marks map[string]string) []practice.DueItem {
	var missed []study.Progress
	for _, rows := range m.missed {
		missed = append(missed, rows...)
	}
	slices.SortStableFunc(missed, func(a, b study.Progress) int {
		return cmp.Or(cmp.Compare(b.Wrong, a.Wrong), b.LastSeen.Compare(a.LastSeen), cmp.Compare(a.ItemKind, b.ItemKind), cmp.Compare(a.ItemKey, b.ItemKey))
	})
	askable := func(item practice.DueItem) bool {
		return marks[item.ItemKey] != domain.MarkKnown && resolves(item)
	}
	var corrections, others []practice.DueItem
	for _, c := range m.corrections {
		if item := (practice.DueItem{Kind: domain.ItemSentence, ItemKey: c.Sentence().ItemKey()}); askable(item) {
			corrections = append(corrections, item)
		}
	}
	for _, p := range missed {
		if item := (practice.DueItem{Kind: p.ItemKind, ItemKey: p.ItemKey, Direction: p.Direction}); askable(item) {
			others = append(others, item)
		}
	}
	var out []practice.DueItem
	seen := map[roundItem]bool{}
	add := func(item practice.DueItem) {
		if key := (roundItem{item.Kind, item.ItemKey}); !seen[key] {
			seen[key] = true
			out = append(out, item)
		}
	}
	for i := range max(len(corrections), len(others)) {
		if i < len(corrections) {
			add(corrections[i])
		}
		if i < len(others) {
			add(others[i])
		}
	}
	return out
}

// mistakeRound is the learner's practice round over m.
func (h *Handler) mistakeRound(ctx context.Context, userID int64, m mistakes) []practice.DueItem {
	return m.round(h.itemResolver(ctx, userID, nil), h.scheduler.MarksFor(ctx, userID))
}

// handleMistakesQuiz serves the next unanswered question of a notebook round.
// Like a lesson check it keeps no round state: the round is the notebook's
// order, less what the learner answered since the round started.
func (h *Handler) handleMistakesQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx := r.Context()
	since := parseRoundStart(r.URL.Query(), time.Now())
	items := h.mistakeRound(ctx, userID, h.loadMistakes(ctx, userID, h.reviewKinds()))
	h.askNextUnanswered(w, r, userID, items, since, mistakesRoundSize, mistakesHref(since), nil)
}
