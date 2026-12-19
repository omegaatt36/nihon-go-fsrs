package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type homeCardView struct {
	Kind     study.ItemKind
	Title    string
	Due      dueCountView
	Coverage progressView
	// Started is true once the learner has answered this drill, or when
	// their history is unavailable, so the home screen can tuck away the
	// drills they have not begun.
	Started bool
}

// streakView carries the learner's current consecutive active-day count.
// Show distinguishes a real count (including 0) from "no data source", so a
// missing database omits the figure instead of rendering a fake zero.
type streakView struct {
	Show  bool
	Count int
}

type homeView struct {
	Day           *learningDay
	Plan          study.DailyPlan
	PlanAvailable bool
	TotalDue      dueCountView
	Streak        streakView
	Cards         []homeCardView
	WordPath      wordPathView
	LearningState string
	TodayAnswers  int
	// Linking into /ui/quiz?kind=due with TotalDue zero would bounce the learner
	// into due_unavailable, so home hides the 今日の復習 entry instead.
	DueAvailable bool
	// IsAdmin gates the /ui/admin entry.
	IsAdmin bool
	// ReminderConfigured gates the リマインダー設定 entry: without a settings
	// store the /ui/reminder page is a dead end, so home omits the link.
	ReminderConfigured bool
	// AgentsConfigured gates the AI assistants entry.
	AgentsConfigured bool
	// LiveAvailable gates the AI会話 entry: the voice chat must be configured
	// and this learner allowed to spend on it.
	LiveAvailable bool
	// RolePlayAvailable gates the scene practice entry the same way.
	RolePlayAvailable bool
	// CoursesAvailable gates the 我的課本 entry.
	CoursesAvailable bool
	// MockAvailable gates the mock test entry.
	MockAvailable bool
	// Tracks are the training focuses the learner can pick: JLPT levels and
	// textbooks. DefaultTrack is shown until they pick one.
	Tracks       []trackView
	DefaultTrack string
}

// isAdmin mirrors requireAdmin’s identity check.
func (h *Handler) isAdmin(userID int64) bool {
	if h.adminID == 0 {
		return false
	}
	return userID == h.adminID
}

// homeCard builds one drill's card view. Indexing a nil dueCounts map reads zero;
// Due.Show being false, not the zero itself, keeps the figure off the page.
func homeCard(kind study.ItemKind, title string, dueCounts map[study.ItemKind]int, hasDueRepo bool, coverage progressView) homeCardView {
	return homeCardView{
		Kind:     kind,
		Title:    title,
		Due:      dueCountView{Show: hasDueRepo, Count: dueCounts[kind]},
		Coverage: coverage,
	}
}

func (h *Handler) handleHome(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	// One clock for the whole request: two independent time.Now() calls could
	// straddle local midnight and mix a day-D due total with a day-D+1 streak.
	now := time.Now()
	dueCounts, err := h.scheduler.DueCounts(r.Context(), userID, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load due counts", "error", err)
	}
	// A nil map means no progress database; a non-nil empty map means nothing is due yet.
	// Repository errors fold into the same omit state instead of failing the page.
	hasDueRepo := err == nil && dueCounts != nil

	// Streak degrades like DueCounts: a nil scheduler omits the figure
	// entirely; a configured database always shows the count, including 0
	// — an inactive learner sees a truthful 0, never a nonzero guess.
	streak := streakView{}
	if h.scheduler != nil {
		count, err := h.scheduler.Streak(r.Context(), userID, now)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load streak", "error", err)
		} else {
			streak = streakView{Show: true, Count: count}
		}
	}

	plan, planAvailable, planErr := h.scheduler.DailyPlan(r.Context(), userID, now)
	if planErr != nil {
		slog.WarnContext(r.Context(), "failed to load daily plan", "error", planErr)
		planAvailable = false
	}

	cards := []homeCardView{
		homeCard(domain.ItemKana, kindTitle(domain.ItemKana), dueCounts, hasDueRepo, h.kanaProgress(r.Context(), userID, domain.SetAll)),
	}
	if h.wordQuiz != nil {
		cards = append(cards, homeCard(domain.ItemVocab, kindTitle(domain.ItemVocab), dueCounts, hasDueRepo, h.vocabProgress(r.Context(), userID, domain.SetAllWords)))
	}
	if h.verbQuiz != nil {
		cards = append(cards, homeCard(domain.ItemVerb, kindTitle(domain.ItemVerb), dueCounts, hasDueRepo, h.verbProgress(r.Context(), userID, domain.SetAllWords)))
	}
	if h.adjectiveQuiz != nil {
		cards = append(cards, homeCard(domain.ItemAdjective, kindTitle(domain.ItemAdjective), dueCounts, hasDueRepo, h.adjectiveProgress(r.Context(), userID, domain.SetAllWords)))
	}
	if h.particleQuiz != nil {
		cards = append(cards, homeCard(domain.ItemParticle, kindTitle(domain.ItemParticle), dueCounts, hasDueRepo, h.particleProgress(r.Context(), userID, domain.SetAllWords)))
	}
	if h.clozeQuiz != nil {
		cards = append(cards, homeCard(domain.ItemCloze, kindTitle(domain.ItemCloze), dueCounts, hasDueRepo, h.clozeProgress(r.Context(), userID, domain.SetAllWords)))
	}
	if progress, ok := h.sentenceProgress(r.Context(), userID); ok {
		cards = append(cards, homeCard(domain.ItemSentence, kindTitle(domain.ItemSentence), dueCounts, hasDueRepo, progress))
	}
	if progress, ok := h.grammarProgress(r.Context(), userID); ok {
		cards = append(cards, homeCard(domain.ItemGrammar, kindTitle(domain.ItemGrammar), dueCounts, hasDueRepo, progress))
	}
	if progress, ok := h.orderProgress(r.Context(), userID); ok {
		cards = append(cards, homeCard(domain.ItemOrder, kindTitle(domain.ItemOrder), dueCounts, hasDueRepo, progress))
	}
	cards = append(cards, homeCard(domain.ItemCounter, kindTitle(domain.ItemCounter), dueCounts, hasDueRepo, h.counterProgress(r.Context(), userID)))
	if h.kanjiQuiz != nil {
		cards = append(cards, homeCard(domain.ItemKanji, kindTitle(domain.ItemKanji), dueCounts, hasDueRepo, h.kanjiProgress(r.Context(), userID, domain.SetAllWords)))
	}
	total := 0
	for _, card := range cards {
		total += card.Due.Count
	}
	h.markStarted(r.Context(), userID, now, cards, hasDueRepo)
	learningState, todayAnswers := h.homeLearningState(r, userID, now, plan, cards, hasDueRepo && planErr == nil, total)
	newLimit := wordPathLimit(plan, planAvailable)
	var day *learningDay
	if hasDueRepo && planAvailable && learningState != "unavailable" {
		if zone, err := domain.ParseTimezone(plan.Timezone); err == nil {
			now = now.In(zone)
		}
		day = h.learningDay(r, userID, now)
		if day != nil {
			day.ShadowDue = dueCounts[domain.ItemShadow]
		}
	}
	progress, progressOK := h.loadWordProgress(r.Context(), userID)
	path := h.wordPath(progress, progressOK, newLimit)
	tracks, defaultTrack := h.homeTracks(r.Context(), userID, progress, progressOK, path, newLimit, day)
	if err := h.render(w, r, "home", homeView{
		Day:                day,
		Plan:               plan,
		PlanAvailable:      planAvailable,
		TotalDue:           dueCountView{Show: hasDueRepo, Count: total},
		Streak:             streak,
		Cards:              cards,
		WordPath:           path,
		LearningState:      learningState,
		TodayAnswers:       todayAnswers,
		DueAvailable:       hasDueRepo && total > 0,
		IsAdmin:            h.isAdmin(userID),
		ReminderConfigured: h.reminderSettings != nil,
		AgentsConfigured:   h.accessTokens != nil,
		LiveAvailable:      h.aiAvailable(userID, domain.AILive),
		RolePlayAvailable:  h.aiAvailable(userID, domain.AIRolePlay),
		CoursesAvailable:   h.courses != nil,
		MockAvailable:      h.mockExams != nil,
		Tracks:             tracks,
		DefaultTrack:       defaultTrack,
	}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render home", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// markStarted sets Started on each card. A card with mastered or due items is
// started without asking; without a history every card counts as started.
func (h *Handler) markStarted(ctx context.Context, userID int64, now time.Time, cards []homeCardView, hasHistory bool) {
	for i := range cards {
		c := &cards[i]
		if !hasHistory || c.Coverage.Have > 0 || c.Due.Count > 0 {
			c.Started = true
			continue
		}
		stats, err := h.scheduler.Stats(ctx, userID, c.Kind, now)
		if err != nil {
			slog.WarnContext(ctx, "failed to load drill history", "error", err, "kind", c.Kind)
			c.Started = true
			continue
		}
		c.Started = stats.TotalCorrect+stats.TotalWrong > 0
	}
}

// wordPathLimit is the daily new-item limit the path's estimate uses, or 0 when
// the plan is unavailable and no estimate should be shown.
func wordPathLimit(plan study.DailyPlan, available bool) int {
	if !available {
		return 0
	}
	return plan.NewLimit
}

func (h *Handler) homeLearningState(r *http.Request, userID int64, now time.Time, plan study.DailyPlan, cards []homeCardView, available bool, due int) (string, int) {
	if !available {
		return "unavailable", 0
	}
	if zone, err := time.LoadLocation(plan.Timezone); err == nil {
		now = now.In(zone)
	}
	days, err := h.scheduler.DailyAnswers(r.Context(), userID, now, 1)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load today's answers", "error", err)
		if due > 0 {
			return "due", 0
		}
		return "unavailable", 0
	}
	today := 0
	if len(days) > 0 {
		today = days[0].Total
	}
	if due > 0 {
		return "due", today
	}
	if today > 0 {
		return "completed", today
	}
	for _, card := range cards {
		stats, err := h.scheduler.Stats(r.Context(), userID, card.Kind, now)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load learning history", "error", err)
			return "unavailable", 0
		}
		if stats.TotalCorrect+stats.TotalWrong > 0 {
			return "idle", 0
		}
	}
	return "new", 0
}
