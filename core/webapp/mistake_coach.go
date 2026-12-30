package webapp

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	coachWindow     = 30 * 24 * time.Hour
	coachMinRepeats = 2
	maxCoachGroups  = 3
	maxCoachItems   = 3
)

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

func (h *Handler) recurringMistakes(ctx context.Context, userID int64, inputs drillInputs, now time.Time) []recurringMistakeView {
	if h.mistakes == nil || h.mistakePattern == nil {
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
		pattern, ok := h.mistakePattern(m)
		if !ok {
			continue
		}
		id := pattern.Name
		if pattern.PerKind {
			id += "\x00" + string(m.Kind) + "\x00" + pattern.Detail
		}
		g := groups[id]
		if g == nil {
			g = &recurringMistakeView{Pattern: pattern.Name, Kind: m.Kind, Detail: pattern.Detail}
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
	slices.SortStableFunc(out, func(a, b recurringMistakeView) int { return b.Count - a.Count })
	return out[:min(maxCoachGroups, len(out))]
}
