package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type homeCardView struct {
	Kind     study.ItemKind
	Title    string
	Due      dueCountView
	Coverage webpart.Progress
	// Started is true once the learner has answered this drill, or when
	// their history is unavailable, so the home screen can tuck away the
	// drills they have not begun.
	Started bool
}

// streakView counts the learner's practice by week, so a day off never breaks
// it; see domain.WeeklyStreak. Show distinguishes real counts (including 0)
// from "no data source", so a missing database omits the figures instead of
// rendering fake zeros.
type streakView struct {
	Show         bool
	DaysThisWeek int
	Weeks        int
	// WeekGoal is how many active days count a week toward Weeks.
	WeekGoal int
}

type homeView struct {
	Day           *learningDay
	Plan          study.DailyPlan
	PlanAvailable bool
	// MoreNewItems is how many new items the learner may add for today now that
	// the limit is reached; 0 offers none.
	MoreNewItems  int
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
	// ReadingAvailable gates the reading entry: only some study languages come
	// with reading pages.
	ReadingAvailable bool
	// WordListAvailable gates the word list entry: only some study languages
	// come with one.
	WordListAvailable bool
	// Readable lists the built-in passages the learner can read now.
	Readable []webpart.ReadablePassage `json:",omitempty"`
	// Resting counts the cards out of the queue after too many missed days.
	Resting int `json:",omitempty"`
	// CoursesAvailable gates the 我的課本 entry.
	CoursesAvailable bool
	// MockAvailable gates the mock test entry.
	MockAvailable bool
	// Tracks are the training focuses the learner can pick: JLPT levels and
	// textbooks. DefaultTrack is shown until they pick one.
	Tracks       []trackView
	DefaultTrack string
	// Recap looks back on last week during the first days of a week.
	Recap *weeklyRecapView `json:",omitempty"`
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
func homeCard(kind study.ItemKind, title string, dueCounts map[study.ItemKind]int, hasDueRepo bool, coverage webpart.Progress) homeCardView {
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
	// Its zone is the learner's, whose calendar activity days are kept on.
	now := time.Now()
	plan, planAvailable, planErr := h.scheduler.DailyPlan(r.Context(), userID, now)
	if planErr != nil {
		slog.WarnContext(r.Context(), "failed to load daily plan", "error", planErr)
		planAvailable = false
	}
	if planAvailable {
		now = inPlanZone(plan, now)
	}
	dueCounts, err := h.dueCounts(r.Context(), userID, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load due counts", "error", err)
	}
	// A nil map means no progress database; a non-nil empty map means nothing is due yet.
	// Repository errors fold into the same omit state instead of failing the page.
	hasDueRepo := err == nil && dueCounts != nil

	// Streak degrades like DueCounts: a nil scheduler omits the figures
	// entirely; a configured database always shows the counts, including 0
	// — an inactive learner sees a truthful 0, never a nonzero guess.
	streak := streakView{}
	if h.scheduler != nil {
		week, err := h.scheduler.WeekStreak(r.Context(), userID, now)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load week streak", "error", err)
		} else {
			streak = streakView{Show: true, DaysThisWeek: week.DaysThisWeek, Weeks: week.Weeks, WeekGoal: domain.ActiveDaysPerWeek}
		}
	}

	recap := h.weeklyRecap(r.Context(), userID, now)

	cards := []homeCardView{}
	for _, kind := range h.drillKinds {
		d := h.drills[kind]
		if !d.Available() {
			continue
		}
		if coverage, ok := d.Coverage(r.Context(), userID); ok {
			cards = append(cards, homeCard(kind, d.Title, dueCounts, hasDueRepo, coverage))
		}
	}
	total := 0
	for _, card := range cards {
		total += card.Due.Count
	}
	h.markStarted(r.Context(), userID, now, cards, hasDueRepo)
	learningState, todayAnswers := h.homeLearningState(r, userID, now, cards, hasDueRepo && planErr == nil, total)
	newLimit := wordPathLimit(plan, planAvailable)
	var day *learningDay
	if hasDueRepo && planAvailable && learningState != "unavailable" {
		day = h.learningDay(r, userID, now)
		if day != nil {
			day.ShadowDue = dueCounts[domain.ItemShadow]
		}
	}
	progress, progressOK := h.loadWordProgress(r.Context(), userID)
	path := h.wordPath(progress, progressOK, newLimit)
	tracks, defaultTrack := h.homeTracks(r.Context(), userID, progress, progressOK, path, newLimit, day)
	var readable []webpart.ReadablePassage
	if h.readable != nil {
		readable = h.readable(r.Context(), userID, progress)
	}
	if err := h.render(w, r, "home", homeView{
		Day:                day,
		Plan:               plan,
		PlanAvailable:      planAvailable,
		MoreNewItems:       homeMoreNewItems(plan, planAvailable),
		TotalDue:           dueCountView{Show: hasDueRepo, Count: total},
		Streak:             streak,
		Recap:              recap,
		Cards:              cards,
		WordPath:           path,
		LearningState:      learningState,
		TodayAnswers:       todayAnswers,
		DueAvailable:       hasDueRepo && total > 0,
		IsAdmin:            h.isAdmin(userID),
		ReminderConfigured: h.reminderSettings != nil,
		AgentsConfigured:   h.accessTokens != nil,
		LiveAvailable:      h.aiAvailable(r.Context(), userID, domain.AILive),
		RolePlayAvailable:  h.aiAvailable(r.Context(), userID, domain.AIRolePlay),
		ReadingAvailable:   h.hasPage("reading"),
		WordListAvailable:  h.hasPage("browse"),
		Readable:           readable,
		Resting:            len(h.restingCards(r, userID, h.reviewKinds(), now)),
		CoursesAvailable:   h.courses != nil,
		MockAvailable:      h.hasPage("mock"),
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

func (h *Handler) homeLearningState(r *http.Request, userID int64, now time.Time, cards []homeCardView, available bool, due int) (string, int) {
	if !available {
		return "unavailable", 0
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
