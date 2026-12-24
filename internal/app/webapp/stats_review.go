package webapp

import (
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learning"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// statsBandView is one retention band's item count.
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

// forecastHorizonDays is the forecast window the stats page requests in one
// Forecast call: the first forecastBarDays render as bars, all
// forecastHorizonDays sum into the total.
const (
	forecastBarDays     = 7
	forecastHorizonDays = 30
)

// weekdayLabels indexes a time.Weekday() into short weekday names.
var weekdayLabels = [...]string{"日", "一", "二", "三", "四", "五", "六"}

// forecastDayView is one bar of the stats page's 7-day due forecast.
type forecastDayView struct {
	// Date is the learner-local calendar day 'YYYY-MM-DD'.
	Date string
	// DateLabel is the MM/DD form shown on the bar.
	DateLabel string
	// Weekday is the short weekday name.
	Weekday string
	// DueCount is the number of items due that day; zero keeps the day visible.
	DueCount int
	// WidthPct scales the bar to the week's busiest day, 0..100.
	WidthPct int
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
	Sections         []statsSectionView
	Forecast         []forecastDayView
	Forecast30Days   int
	Recall           study.RecallReport
	Daily            []dailyAnswerView
	DailyTotal       int
	DailyAccuracyPct int
	// TargetRetentionPct is the share of reviews the scheduler aims to keep right.
	TargetRetentionPct int
	// Milestones is nil when milestones are off.
	Milestones *milestonesView `json:",omitempty"`
	// Weeks are the last weeks of practice, this one first.
	Weeks []weekView `json:",omitempty"`
}

func (h *Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	now := h.learnerNow(r, userID, time.Now())
	sections := []statsSectionView{}
	for _, kind := range h.reviewKinds() {
		sections = append(sections, h.statsSection(r, userID, kind, h.drills[kind].title, now))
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

// forecastView builds the 7-day due-forecast bars and the 30-day total from a
// single 30-bucket Forecast call. A nil scheduler or an error degrades to no
// forecast section — a flat all-zero chart would mislead, so the section is
// omitted instead, matching the stats page's informational tone.
func (h *Handler) forecastView(r *http.Request, userID int64, now time.Time) ([]forecastDayView, int) {
	days, err := h.scheduler.Forecast(r.Context(), userID, now, forecastHorizonDays)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load due forecast", "error", err)
		return nil, 0
	}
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

// dailyAnswerView builds the last seven days' answer totals from the
// append-only history. An empty week omits the section rather than drawing a
// flat all-zero chart.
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

// Degrades to an all-zero section on error; the stats page is informational, not load-bearing.
func (h *Handler) statsSection(r *http.Request, userID int64, kind study.ItemKind, title string, now time.Time) statsSectionView {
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
		DueNow:      stats.DueNow,
		AccuracyPct: int(stats.Accuracy() * 100),
		Last7Days:   stats.Last7Days,
	}
}

const reviewMissedLimit = 20

type reviewEntryView struct {
	Label     string
	Correct   int
	Wrong     int
	RetryHref string
	// DetailHref opens a catalog word's detail page, where its memory aid
	// lives; empty for every other kind of item.
	DetailHref string
}

type reviewSectionView struct {
	Kind    study.ItemKind
	Title   string
	Entries []reviewEntryView
}

// reviewCorrectionView is one saved role-play or voice-chat correction in
// the mistakes notebook.
type reviewCorrectionView struct {
	ID        int64
	Said      string
	JA        string
	ZH        string
	Note      string
	RetryHref string
}

type reviewView struct {
	// Corrections are the corrections the learner saved, newest first;
	// CanSaveCorrections says this server keeps them at all.
	Corrections        []reviewCorrectionView
	CanSaveCorrections bool
	// Suggestions are the cards AI assistants suggested, oldest first,
	// waiting for the learner to add or dismiss them.
	Suggestions []reviewSuggestionView `json:",omitempty"`
	Sections    []reviewSectionView
	// PracticeHref starts a round over the notebook, and PracticeCount says
	// how many items it asks; both are empty when there is nothing to ask.
	PracticeHref  string
	PracticeCount int
	// MnemonicAvailable says the word detail pages can offer AI memory aids.
	MnemonicAvailable bool
	// Recurring are the mistakes the learner keeps making, most frequent first.
	Recurring []recurringMistakeView `json:",omitempty"`
	// Resting are the cards out of the queue after too many missed days.
	Resting []restingCardView `json:",omitempty"`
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
		MnemonicAvailable:  h.aiAvailable(ctx, userID, domain.AIMnemonic),
		Recurring:          h.recurringMistakes(ctx, userID, inputs, now),
		Resting:            h.restingCards(r, userID, kinds, h.learnerNow(r, userID, now)),
	}
	for _, c := range m.corrections {
		view.Corrections = append(view.Corrections, reviewCorrectionView{
			ID: c.ID, Said: c.Said, JA: c.Target, ZH: c.Meaning, Note: c.Note,
			RetryHref: h.reviewRetryHref(domain.ItemSentence, c.Sentence().ItemKey(), "", false),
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
		view.Sections = append(view.Sections, h.reviewSection(kind, h.drills[kind].title, m.missed[kind], inputs))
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

// reviewKinds lists the drills this server offers and can serve, in the order
// the statistics and review pages show them.
func (h *Handler) reviewKinds() []study.ItemKind {
	var kinds []study.ItemKind
	for _, kind := range h.drillKinds {
		if h.drills[kind].available(h) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// reviewSection lists one drill's most-missed items; a failed read left
// items empty, which shows the drill as having none.
func (h *Handler) reviewSection(kind study.ItemKind, title string, items []study.Progress, inputs drillInputs) reviewSectionView {
	entries := make([]reviewEntryView, 0, len(items))
	for _, p := range items {
		entries = append(entries, reviewEntryView{
			Label:      h.reviewLabel(kind, p.ItemKey),
			Correct:    p.Correct,
			Wrong:      p.Wrong,
			RetryHref:  h.reviewRetryHref(kind, p.ItemKey, p.Direction, inputs.typed(kind, p.Direction)),
			DetailHref: h.wordDetailHref(kind, p.ItemKey),
		})
	}
	return reviewSectionView{Kind: kind, Title: title, Entries: entries}
}

// wordDetailHref links the drills that practice catalog words to the word's
// detail page.
func (h *Handler) wordDetailHref(kind study.ItemKind, itemKey string) string {
	if !h.drills[kind].wordDetail {
		return ""
	}
	if _, ok := h.catalog.FindWord(itemKey); !ok {
		return ""
	}
	return "/ui/browse/item?key=" + url.QueryEscape(itemKey)
}

// reviewLabel renders an item for display the way its drill names it; a kind
// without a label shows the key as it is.
func (h *Handler) reviewLabel(kind study.ItemKind, itemKey string) string {
	if label := h.drills[kind].label; label != nil {
		return label(h, itemKey)
	}
	return itemKey
}

func grammarLabel(h *Handler, key string) string {
	if h != nil && h.catalog != nil {
		if p, ok := h.catalog.Grammar.PointByKey(key); ok {
			return "第 " + strconv.Itoa(p.Lesson) + " 課：" + p.Title
		}
		if title, ok := h.catalog.OpenGrammar.Title(key, ""); ok {
			return title
		}
	}
	return key
}

func counterLabel(_ *Handler, key string) string {
	if item, ok := domain.CounterByKey(key); ok {
		return item.Written + "（" + item.Readings[0] + "）"
	}
	return key
}

// wordKeyLabel renders a word drill's "Kanji\tKana" key as Kanji（Kana）.
func wordKeyLabel(_ *Handler, key string) string {
	kanji, kana, ok := strings.Cut(key, "\t")
	if !ok {
		return key
	}
	return kanji + "（" + kana + "）"
}

// reviewRetryHref builds a focus-drill URL for one item, using worstDirection so the retry
// hits the learner's weakest axis. Legacy rows with an empty direction fall back to defaults.
func (h *Handler) reviewRetryHref(kind study.ItemKind, itemKey, worstDirection string, typed bool) string {
	d, ok := h.drills[kind]
	if !ok {
		d = h.drills[domain.ItemKana]
	}
	return d.retryHref(itemKey, worstDirection, typed)
}
