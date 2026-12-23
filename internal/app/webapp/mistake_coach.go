package webapp

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	// coachWindow is how far back the coach looks for repeated mistakes.
	coachWindow = 30 * 24 * time.Hour
	// coachMinRepeats is how often a mistake must recur before it is coached.
	coachMinRepeats = 2
	maxCoachGroups  = 3
	maxCoachItems   = 3
)

// recurringMistakeView is one kind of mistake the learner keeps making.
// Pattern is a reading slip (small_tsu, long_vowel, voicing, small_kana),
// particle for two particles mixed up, or form for one conjugated form
// missed again and again. Detail names the particles ("は・が") or the form.
type recurringMistakeView struct {
	Pattern string
	Kind    study.ItemKind
	Detail  string `json:",omitempty"`
	Count   int
	Items   []recurringItemView
}

type recurringItemView struct {
	Label     string
	Expected  string
	Picked    string
	RetryHref string
}

// recurringMistakes groups the learner's recent wrong answers into the
// mistakes that recur, most frequent first. A wrong answer that fits no
// pattern is left to the most-missed lists.
func (h *Handler) recurringMistakes(ctx context.Context, userID int64, inputs drillInputs, now time.Time) []recurringMistakeView {
	if h.mistakes == nil {
		return nil
	}
	records, err := h.mistakes.MistakesSince(ctx, userID, now.Add(-coachWindow))
	if err != nil {
		slog.WarnContext(ctx, "failed to load mistakes", "error", err)
		return nil
	}
	groups := map[string]*recurringMistakeView{}
	var order []string
	for _, m := range records {
		pattern, detail, ok := mistakePattern(m)
		if !ok {
			continue
		}
		id := pattern + "\x00" + string(m.Kind) + "\x00" + detail
		if pattern != "particle" && pattern != "form" {
			id = pattern
		}
		g := groups[id]
		if g == nil {
			g = &recurringMistakeView{Pattern: pattern, Kind: m.Kind, Detail: detail}
			groups[id] = g
			order = append(order, id)
		}
		g.Count++
		href := h.reviewRetryHref(m.Kind, m.Key, m.Direction, inputs.typed(m.Kind, m.Direction))
		if len(g.Items) < maxCoachItems && !slices.ContainsFunc(g.Items, func(it recurringItemView) bool { return it.RetryHref == href }) {
			g.Items = append(g.Items, recurringItemView{Label: h.reviewLabel(m.Kind, m.Key), Expected: m.Expected, Picked: m.Picked, RetryHref: href})
		}
	}
	out := make([]recurringMistakeView, 0, len(order))
	for _, id := range order {
		if g := groups[id]; g.Count >= coachMinRepeats {
			out = append(out, *g)
		}
	}
	// Records come newest first, so among equal counts the most recent leads.
	slices.SortStableFunc(out, func(a, b recurringMistakeView) int { return b.Count - a.Count })
	return out[:min(maxCoachGroups, len(out))]
}

// mistakePattern names the recurring kind of m, if it has one.
func mistakePattern(m domain.MistakeRecord) (pattern, detail string, ok bool) {
	if slip, ok := domain.ReadingSlipOf(m.Expected, m.Picked); ok {
		return string(slip), "", true
	}
	switch m.Kind {
	case domain.ItemParticle:
		pair := []string{strings.TrimSpace(m.Expected), strings.TrimSpace(m.Picked)}
		if pair[1] == "" {
			return "", "", false
		}
		slices.Sort(pair)
		return "particle", pair[0] + "・" + pair[1], true
	case domain.ItemVerb, domain.ItemAdjective:
		return "form", m.Direction, true
	}
	return "", "", false
}
