package webapp

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// statsBandView is one retention band's item count.
type statsBandView struct {
	Label string
	Count int
}

type statsSectionView struct {
	Kind        domain.ItemKind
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
	Recall           domain.RecallReport
	Daily            []dailyAnswerView
	DailyTotal       int
	DailyAccuracyPct int
}

func (h *Handler) handleStats(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	now := time.Now()
	sections := []statsSectionView{h.statsSection(r, userID, domain.ItemKana, kindTitle(domain.ItemKana), now)}
	if h.wordQuiz != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemVocab, kindTitle(domain.ItemVocab), now))
	}
	if h.verbQuiz != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemVerb, kindTitle(domain.ItemVerb), now))
	}
	if h.adjectiveQuiz != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemAdjective, kindTitle(domain.ItemAdjective), now))
	}
	if h.particleQuiz != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemParticle, kindTitle(domain.ItemParticle), now))
	}
	if h.clozeQuiz != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemCloze, kindTitle(domain.ItemCloze), now))
	}
	if h.courses != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemSentence, kindTitle(domain.ItemSentence), now))
	}
	if h.courses != nil || len(h.catalog.OpenGrammarDrill("")) > 0 {
		sections = append(sections, h.statsSection(r, userID, domain.ItemGrammar, kindTitle(domain.ItemGrammar), now))
	}
	if h.courses != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemOrder, kindTitle(domain.ItemOrder), now))
	}
	sections = append(sections, h.statsSection(r, userID, domain.ItemCounter, kindTitle(domain.ItemCounter), now))
	if h.kanjiQuiz != nil {
		sections = append(sections, h.statsSection(r, userID, domain.ItemKanji, kindTitle(domain.ItemKanji), now))
	}

	forecast, total30 := h.forecastView(r, userID, now)
	daily, dailyTotal, dailyAccuracy := h.dailyAnswerView(r, userID, now)
	var recall domain.RecallReport
	if h.scheduler != nil {
		var err error
		recall, err = h.scheduler.RecallReport(r.Context(), userID, now)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to load recall report", "error", err)
		}
	}

	if err := h.render(w, r, "stats", statsView{
		Sections:         sections,
		Forecast:         forecast,
		Forecast30Days:   total30,
		Recall:           recall,
		Daily:            daily,
		DailyTotal:       dailyTotal,
		DailyAccuracyPct: dailyAccuracy,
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
func (h *Handler) statsSection(r *http.Request, userID int64, kind domain.ItemKind, title string, now time.Time) statsSectionView {
	stats, err := h.scheduler.Stats(r.Context(), userID, kind, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load stats", "error", err, "kind", kind)
		return statsSectionView{Kind: kind, Title: title}
	}
	bands := make([]statsBandView, domain.RetentionBands)
	for i, label := range domain.RetentionBandLabels {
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
	Kind    domain.ItemKind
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
}

func (h *Handler) handleReview(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	inputs := h.loadDrillInputs(r, userID)
	kinds := h.reviewKinds()
	m := h.loadMistakes(ctx, userID, kinds)
	view := reviewView{
		Corrections:        make([]reviewCorrectionView, 0, len(m.corrections)),
		CanSaveCorrections: h.corrections != nil,
		Sections:           make([]reviewSectionView, 0, len(kinds)),
		MnemonicAvailable:  h.aiAvailable(userID, domain.AIMnemonic),
	}
	for _, c := range m.corrections {
		view.Corrections = append(view.Corrections, reviewCorrectionView{
			ID: c.ID, Said: c.Said, JA: c.Target, ZH: c.Meaning, Note: c.Note,
			RetryHref: reviewRetryHref(domain.ItemSentence, c.Sentence().ItemKey(), "", false),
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
		view.Sections = append(view.Sections, h.reviewSection(kind, kindTitle(kind), m.missed[kind], inputs))
	}
	if n := len(h.mistakeRound(ctx, userID, m)); n > 0 {
		view.PracticeHref, view.PracticeCount = mistakesHref(time.Time{}), min(n, mistakesRoundSize)
	}
	if err := h.render(w, r, "review", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render review", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// reviewKinds lists the drills the review page covers: those this server
// offers, in the order the page shows them.
func (h *Handler) reviewKinds() []domain.ItemKind {
	kinds := []domain.ItemKind{domain.ItemKana}
	if h.wordQuiz != nil {
		kinds = append(kinds, domain.ItemVocab)
	}
	if h.verbQuiz != nil {
		kinds = append(kinds, domain.ItemVerb)
	}
	if h.adjectiveQuiz != nil {
		kinds = append(kinds, domain.ItemAdjective)
	}
	if h.particleQuiz != nil {
		kinds = append(kinds, domain.ItemParticle)
	}
	if h.clozeQuiz != nil {
		kinds = append(kinds, domain.ItemCloze)
	}
	if h.courses != nil {
		kinds = append(kinds, domain.ItemSentence)
	}
	if h.courses != nil || len(h.catalog.OpenGrammarDrill("")) > 0 {
		kinds = append(kinds, domain.ItemGrammar)
	}
	if h.courses != nil {
		kinds = append(kinds, domain.ItemOrder)
	}
	kinds = append(kinds, domain.ItemCounter)
	if h.kanjiQuiz != nil {
		kinds = append(kinds, domain.ItemKanji)
	}
	return kinds
}

// reviewSection lists one drill's most-missed items; a failed read left
// items empty, which shows the drill as having none.
func (h *Handler) reviewSection(kind domain.ItemKind, title string, items []domain.Progress, inputs drillInputs) reviewSectionView {
	entries := make([]reviewEntryView, 0, len(items))
	for _, p := range items {
		entries = append(entries, reviewEntryView{
			Label:      h.reviewLabel(kind, p.ItemKey),
			Correct:    p.Correct,
			Wrong:      p.Wrong,
			RetryHref:  reviewRetryHref(kind, p.ItemKey, p.Direction, inputs.typed(kind, p.Direction)),
			DetailHref: h.wordDetailHref(kind, p.ItemKey),
		})
	}
	return reviewSectionView{Kind: kind, Title: title, Entries: entries}
}

// wordDetailHref links the drills that practice catalog words to the word's
// detail page.
func (h *Handler) wordDetailHref(kind domain.ItemKind, itemKey string) string {
	if kind != domain.ItemVocab && kind != domain.ItemVerb && kind != domain.ItemAdjective {
		return ""
	}
	if _, ok := h.catalog.FindWord(itemKey); !ok {
		return ""
	}
	return "/ui/browse/item?key=" + url.QueryEscape(itemKey)
}

// Renders a word drill's "Kanji\tKana" key as Kanji（Kana）for display; other keys pass through.
func (h *Handler) reviewLabel(kind domain.ItemKind, itemKey string) string {
	if kind == domain.ItemGrammar {
		if h != nil && h.catalog != nil {
			if p, ok := h.catalog.Grammar.PointByKey(itemKey); ok {
				return "第 " + strconv.Itoa(p.Lesson) + " 課：" + p.Title
			}
			if title, ok := h.catalog.OpenGrammar.Title(itemKey, ""); ok {
				return title
			}
		}
		return itemKey
	}
	if kind == domain.ItemCounter {
		if item, ok := domain.CounterByKey(itemKey); ok {
			return item.Written + "（" + item.Readings[0] + "）"
		}
		return itemKey
	}
	if kind == domain.ItemKanji {
		if h != nil && h.kanjiQuiz != nil {
			if item, ok := h.kanjiQuiz.Find(itemKey); ok {
				return item.Char + "（" + strings.Join(item.PrimaryReadings(), "・") + "）"
			}
		}
		return itemKey
	}
	if kind != domain.ItemVocab && kind != domain.ItemVerb && kind != domain.ItemAdjective && kind != domain.ItemParticle && kind != domain.ItemCloze {
		return itemKey
	}
	kanji, kana, ok := strings.Cut(itemKey, "\t")
	if !ok {
		return itemKey
	}
	return kanji + "（" + kana + "）"
}

// reviewRetryHref builds a focus-drill URL for one item, using worstDirection so the retry
// hits the learner's weakest axis. Legacy rows with an empty direction fall back to defaults.
func reviewRetryHref(kind domain.ItemKind, itemKey, worstDirection string, typed bool) string {
	switch kind {
	case domain.ItemVocab:
		direction := domain.WordDirection(worstDirection).Default()
		href := "/ui/quiz?kind=vocab&direction=" + url.QueryEscape(string(direction)) + "&set=all&focus=" + url.QueryEscape(itemKey)
		if typed {
			href += "&input=type"
		}
		return href
	case domain.ItemVerb:
		form := domain.VerbForm(worstDirection).Default()
		return "/ui/quiz?kind=verb&form=" + url.QueryEscape(string(form)) + "&set=all&focus=" + url.QueryEscape(itemKey)
	case domain.ItemAdjective:
		form := domain.AdjForm(worstDirection).Default()
		return "/ui/quiz?kind=adjective&form=" + url.QueryEscape(string(form)) + "&set=all&focus=" + url.QueryEscape(itemKey)
	case domain.ItemParticle:
		// Single choice-only mode; focus alone pins the item.
		return "/ui/quiz?kind=particle&set=all&focus=" + url.QueryEscape(itemKey)
	case domain.ItemCounter:
		return counterNextHref(domain.CounterAllGroups) + "&focus=" + url.QueryEscape(itemKey)
	case domain.ItemKanji:
		return kanjiNextHref(domain.KanjiDirection(worstDirection).Default(), domain.SetAllWords) + "&focus=" + url.QueryEscape(itemKey)
	case domain.ItemCloze:
		href := "/ui/quiz?kind=cloze&set=all&focus=" + url.QueryEscape(itemKey)
		if typed {
			href += "&input=type"
		}
		return href
	case domain.ItemSentence:
		return "/ui/quiz?kind=sentence&focus=" + url.QueryEscape(itemKey)
	case domain.ItemGrammar:
		return grammarNextHref(courseScope{}, false) + "&focus=" + url.QueryEscape(itemKey)
	case domain.ItemOrder:
		return orderNextHref(courseScope{}, false) + "&focus=" + url.QueryEscape(itemKey)
	default:
		mode, direction := domain.ParseKanaProgressDirection(worstDirection)
		if domain.IsLoanwordKey(itemKey) {
			// A hiragana retry could not ask a katakana-only sound.
			mode = domain.ModeKatakana
		}
		href := "/ui/quiz?mode=" + string(mode) + "&direction=" + url.QueryEscape(string(direction)) + "&set=all&focus=" + url.QueryEscape(itemKey)
		if typed {
			href += "&input=type"
		}
		return href
	}
}
