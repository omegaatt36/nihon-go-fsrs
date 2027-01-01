package webapp

import (
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/learning"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

type statsBandView struct {
	Label string
	Count int
}

type statsSectionView struct {
	Kind        study.ItemKind
	Title       string
	Bands       []statsBandView
	DueNow      int
	AccuracyPct int
	Last7Days   int
}

const (
	forecastBarDays     = 7
	forecastHorizonDays = 30
)

var weekdayLabels = [...]string{"日", "一", "二", "三", "四", "五", "六"}

type forecastDayView struct {
	Date      string
	DateLabel string
	Weekday   string
	DueCount  int
	WidthPct  int
}

type dailyAnswerView struct {
	Date        string
	DateLabel   string
	Weekday     string
	Total       int
	Correct     int
	AccuracyPct int
	WidthPct    int
}

type statsView struct {
	Sections           []statsSectionView
	Forecast           []forecastDayView
	Forecast30Days     int
	Recall             study.RecallReport
	Daily              []dailyAnswerView
	DailyTotal         int
	DailyAccuracyPct   int
	TargetRetentionPct int
	Milestones         *milestonesView `json:",omitempty"`
	Weeks              []weekView      `json:",omitempty"`
}

func (h *Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	now := h.learnerNow(r, userID, time.Now())
	due, err := h.dueCounts(r.Context(), userID, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load due counts", "error", err)
	}
	sections := []statsSectionView{}
	for _, kind := range h.reviewKinds() {
		sections = append(sections, h.statsSection(r, userID, kind, h.drills[kind].Title, due[kind], now))
	}

	forecast, total30 := h.forecastView(r, userID, now)
	daily, dailyTotal, dailyAccuracy := h.dailyAnswerView(r, userID, now)
	var recall study.RecallReport
	if h.scheduler != nil {
		var err error
		recall, err = h.scheduler.RecallReport(r.Context(), userID, now)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load recall report", "error", err)
		}
	}

	var weeks []weekView
	if h.scheduler != nil {
		var err error
		if weeks, err = h.recentWeeks(r.Context(), userID, now, weeksShown); err != nil {
			slog.WarnContext(r.Context(), "failed to load practice by week", "error", err)
		}
	}

	if err := h.render(w, r, "stats", statsView{
		Sections:           sections,
		Forecast:           forecast,
		Forecast30Days:     total30,
		Recall:             recall,
		Daily:              daily,
		DailyTotal:         dailyTotal,
		DailyAccuracyPct:   dailyAccuracy,
		TargetRetentionPct: int(math.Round(learning.TargetRetention * 100)),
		Milestones:         h.milestoneList(r.Context(), userID, now),
		Weeks:              weeks,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render stats", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) forecastView(r *http.Request, userID int64, now time.Time) ([]forecastDayView, int) {
	days, err := h.scheduler.Forecast(r.Context(), userID, now, forecastHorizonDays, h.countsAsDue(r.Context(), userID))
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load due forecast", "error", err)
		return nil, 0
	}
	untested, err := h.untestedItems(r.Context(), userID, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load untested items for the forecast", "error", err)
		return nil, 0
	}
	untested.addTo(days)
	if len(days) == 0 {
		return nil, 0
	}

	week := days
	if len(week) > forecastBarDays {
		week = week[:forecastBarDays]
	}
	busiest := 0
	for _, d := range week {
		if d.DueCount > busiest {
			busiest = d.DueCount
		}
	}

	views := make([]forecastDayView, len(week))
	for i, d := range week {
		v := forecastDayView{Date: d.Date, DueCount: d.DueCount}
		if t, err := time.ParseInLocation(time.DateOnly, d.Date, now.Location()); err == nil {
			v.DateLabel = t.Format("01/02")
			v.Weekday = weekdayLabels[int(t.Weekday())]
		} else {
			v.DateLabel = d.Date
		}
		if busiest > 0 {
			v.WidthPct = d.DueCount * 100 / busiest
		}
		views[i] = v
	}

	total := 0
	for _, d := range days {
		total += d.DueCount
	}
	return views, total
}

func (h *Handler) dailyAnswerView(r *http.Request, userID int64, now time.Time) ([]dailyAnswerView, int, int) {
	const days = 7
	if h.scheduler == nil {
		return nil, 0, 0
	}
	counts, err := h.scheduler.DailyAnswers(r.Context(), userID, now, days)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load daily answers", "error", err)
		return nil, 0, 0
	}
	total, correct, busiest := 0, 0, 0
	for _, d := range counts {
		total += d.Total
		correct += d.Correct
		busiest = max(busiest, d.Total)
	}
	if total == 0 {
		return nil, 0, 0
	}

	views := make([]dailyAnswerView, len(counts))
	for i, d := range counts {
		v := dailyAnswerView{Date: d.Day, Total: d.Total, Correct: d.Correct}
		if t, err := time.ParseInLocation(time.DateOnly, d.Day, now.Location()); err == nil {
			v.DateLabel = t.Format("01/02")
			v.Weekday = weekdayLabels[int(t.Weekday())]
		} else {
			v.DateLabel = d.Day
		}
		if busiest > 0 {
			v.WidthPct = d.Total * 100 / busiest
		}
		if d.Total > 0 {
			v.AccuracyPct = d.Correct * 100 / d.Total
		}
		views[i] = v
	}
	return views, total, correct * 100 / total
}

func (h *Handler) statsSection(r *http.Request, userID int64, kind study.ItemKind, title string, due int, now time.Time) statsSectionView {
	stats, err := h.scheduler.Stats(r.Context(), userID, kind, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load stats", "error", err, "kind", kind)
		return statsSectionView{Kind: kind, Title: title}
	}
	bands := make([]statsBandView, study.RetentionBands)
	for i, label := range study.RetentionBandLabels {
		bands[i] = statsBandView{Label: label, Count: stats.Retention[i]}
	}
	return statsSectionView{
		Kind:        kind,
		Title:       title,
		Bands:       bands,
		DueNow:      due,
		AccuracyPct: int(stats.Accuracy() * 100),
		Last7Days:   stats.Last7Days,
	}
}

const reviewMissedLimit = 20

type reviewEntryView struct {
	Label      string
	Correct    int
	Wrong      int
	RetryHref  string
	DetailHref string
}

type reviewSectionView struct {
	Kind    study.ItemKind
	Title   string
	Entries []reviewEntryView
}

type reviewCorrectionView struct {
	ID        int64
	Said      string
	JA        string
	ZH        string
	Note      string
	RetryHref string
}

type reviewView struct {
	Corrections        []reviewCorrectionView
	CanSaveCorrections bool
	Suggestions        []reviewSuggestionView `json:",omitempty"`
	Sections           []reviewSectionView
	PracticeHref       string
	PracticeCount      int
	MnemonicAvailable  bool
	Recurring          []recurringMistakeView `json:",omitempty"`
	Resting            []restingCardView      `json:",omitempty"`
}

func (h *Handler) handleReview(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	now := time.Now()
	inputs := h.loadDrillInputs(r, userID)
	kinds := h.reviewKinds()
	m, err := h.loadMistakes(ctx, userID, kinds)
	if err != nil {
		slog.WarnContext(ctx, "failed to load part of the mistakes notebook", "error", err)
	}
	view := reviewView{
		Corrections:        make([]reviewCorrectionView, 0, len(m.corrections)),
		CanSaveCorrections: h.corrections != nil,
		Sections:           make([]reviewSectionView, 0, len(kinds)),
		MnemonicAvailable:  h.aiAvailable(ctx, userID, ai.Mnemonic),
		Recurring:          h.recurringMistakes(ctx, userID, inputs, now),
		Resting:            h.restingCards(r, userID, kinds, h.learnerNow(r, userID, now)),
	}
	for _, c := range m.corrections {
		view.Corrections = append(view.Corrections, reviewCorrectionView{
			ID: c.ID, Said: c.Said, JA: c.Target, ZH: c.Meaning, Note: c.Note,
			RetryHref: h.reviewRetryHref(drill.KindSentence, c.Sentence().ItemKey(), "", false),
		})
	}
	if h.cardSuggestions != nil {
		suggestions, err := h.cardSuggestions.CardSuggestions(ctx, userID)
		if err != nil {
			slog.WarnContext(ctx, "failed to load card suggestions", "error", err)
		}
		view.Suggestions = suggestionViews(suggestions)
	}
	for _, kind := range kinds {
		view.Sections = append(view.Sections, h.reviewSection(r, kind, h.drills[kind].Title, m.missed[kind], inputs))
	}
	round, err := h.mistakeRound(ctx, userID, m)
	if err != nil {
		slog.WarnContext(ctx, "failed to build a mistakes round", "error", err)
	}
	if n := len(round); n > 0 {
		view.PracticeHref, view.PracticeCount = mistakesHref(time.Time{}), min(n, mistakesRoundSize)
	}
	if err := h.render(w, r, "review", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render review", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) reviewKinds() []study.ItemKind {
	var kinds []study.ItemKind
	for _, kind := range h.drillKinds {
		if h.drills[kind].Available() {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func (h *Handler) reviewSection(r *http.Request, kind study.ItemKind, title string, items []study.Progress, inputs drillInputs) reviewSectionView {
	entries := make([]reviewEntryView, 0, len(items))
	for _, p := range items {
		entries = append(entries, reviewEntryView{
			Label:      h.localReviewLabel(r, kind, p.ItemKey),
			Correct:    p.Correct,
			Wrong:      p.Wrong,
			RetryHref:  h.reviewRetryHref(kind, p.ItemKey, p.Direction, inputs.typed(kind, p.Direction)),
			DetailHref: h.detailHref(kind, p.ItemKey),
		})
	}
	return reviewSectionView{Kind: kind, Title: title, Entries: entries}
}

func (h *Handler) detailHref(kind study.ItemKind, itemKey string) string {
	if href := h.drills[kind].DetailHref; href != nil {
		return href(itemKey)
	}
	return ""
}

func (h *Handler) reviewLabel(kind study.ItemKind, itemKey string) string {
	if label := h.drills[kind].Label; label != nil {
		return label(itemKey)
	}
	return itemKey
}

func (h *Handler) localReviewLabel(r *http.Request, kind study.ItemKind, itemKey string) string {
	if label := h.drills[kind].LabelEN; label != nil && webpart.RequestLocale(r) == "en" {
		return label(itemKey)
	}
	return h.reviewLabel(kind, itemKey)
}

func (h *Handler) reviewRetryHref(kind study.ItemKind, itemKey, worstDirection string, typed bool) string {
	d, ok := h.drills[kind]
	if !ok {
		d = h.defaultDrill()
	}
	return d.RetryHref(itemKey, worstDirection, typed)
}
