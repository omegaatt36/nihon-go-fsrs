package webapp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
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
// leaves its part out and joins the error, so the page can show the rest.
func (h *Handler) loadMistakes(ctx context.Context, userID int64, kinds []study.ItemKind) (mistakes, error) {
	var failed error
	m := mistakes{missed: make(map[study.ItemKind][]study.Progress, len(kinds))}
	if h.corrections != nil {
		saved, err := h.corrections.Corrections(ctx, userID)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("load corrections: %w", err))
		}
		slices.Reverse(saved)
		m.corrections = saved
	}
	for _, kind := range kinds {
		rows, err := h.scheduler.MostMissed(ctx, userID, kind, reviewMissedLimit)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("load most-missed %s items: %w", kind, err))
			continue
		}
		m.missed[kind] = rows
	}
	return m, failed
}

// round orders the notebook into a practice round: corrections and missed
// items take turns, so a round mixes both, and missed items of every drill
// come most-missed first. Items the learner marked known, or that no drill
// can ask now, are left out.
func (m mistakes) round(resolves webpart.AskableFunc, marks map[string]string) ([]practice.DueItem, error) {
	var missed []study.Progress
	for _, rows := range m.missed {
		missed = append(missed, rows...)
	}
	slices.SortStableFunc(missed, func(a, b study.Progress) int {
		return cmp.Or(cmp.Compare(b.Wrong, a.Wrong), b.LastSeen.Compare(a.LastSeen), cmp.Compare(a.ItemKind, b.ItemKind), cmp.Compare(a.ItemKey, b.ItemKey))
	})
	var corrections, others []practice.DueItem
	addAskable := func(items *[]practice.DueItem, item practice.DueItem) error {
		if marks[item.ItemKey] == domain.MarkKnown {
			return nil
		}
		ok, err := resolves(item)
		if err != nil {
			return fmt.Errorf("check a missed %s item: %w", item.Kind, err)
		}
		if ok {
			*items = append(*items, item)
		}
		return nil
	}
	for _, c := range m.corrections {
		if err := addAskable(&corrections, practice.DueItem{Kind: domain.ItemSentence, ItemKey: c.Sentence().ItemKey()}); err != nil {
			return nil, err
		}
	}
	for _, p := range missed {
		if err := addAskable(&others, practice.DueItem{Kind: p.ItemKind, ItemKey: p.ItemKey, Direction: p.Direction}); err != nil {
			return nil, err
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
	return out, nil
}

// mistakeRound is the learner's practice round over m. Resting cards stay out,
// or the round would keep asking the very cards that need the break.
func (h *Handler) mistakeRound(ctx context.Context, userID int64, m mistakes) ([]practice.DueItem, error) {
	items, err := m.round(h.itemResolver(ctx, userID, nil), h.scheduler.MarksFor(ctx, userID))
	if err != nil {
		return nil, err
	}
	resting, err := h.scheduler.RestingCards(ctx, userID, time.Now())
	if err != nil {
		return nil, fmt.Errorf("load resting cards: %w", err)
	}
	return withoutResting(items, resting), nil
}

// handleMistakesQuiz serves the next unanswered question of a notebook round.
// Like a lesson check it keeps no round state: the round is the notebook's
// order, less what the learner answered since the round started.
func (h *Handler) handleMistakesQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx := r.Context()
	since := parseRoundStart(r.URL.Query(), time.Now())
	m, err := h.loadMistakes(ctx, userID, h.reviewKinds())
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to load mistakes", err)
		return
	}
	items, err := h.mistakeRound(ctx, userID, m)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to build a mistakes round", err)
		return
	}
	h.askNextUnanswered(w, r, userID, items, since, mistakesRoundSize, mistakesHref(since), nil)
}
