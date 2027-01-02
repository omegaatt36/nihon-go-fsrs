package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

type homeCardView struct {
	Kind     study.ItemKind
	Title    string
	Due      dueCountView
	Coverage webpart.Progress
	Started  bool
}

type streakView struct {
	Show         bool
	DaysThisWeek int
	Weeks        int
	WeekGoal     int
}

type homeView struct {
	Day                *learningDay
	Plan               study.DailyPlan
	PlanAvailable      bool
	MoreNewItems       int
	TotalDue           dueCountView
	Streak             streakView
	Cards              []homeCardView
	WordPath           wordPathView
	LearningState      string
	TodayAnswers       int
	DueAvailable       bool
	IsAdmin            bool
	ReminderConfigured bool
	AgentsConfigured   bool
	LiveAvailable      bool
	RolePlayAvailable  bool
	ReadingAvailable   bool
	WordListAvailable  bool
	HasGrammarList     bool
	Readable           []webpart.ReadablePassage `json:",omitempty"`
	Resting            int                       `json:",omitempty"`
	CoursesAvailable   bool
	MockAvailable      bool
	Tracks             []trackView
	DefaultTrack       string
	Recap              *weeklyRecapView `json:",omitempty"`
}

func (h *Handler) isAdmin(userID int64) bool {
	if h.adminID == 0 {
		return false
	}
	return userID == h.adminID
}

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
	hasDueRepo := err == nil && dueCounts != nil

	streak := streakView{}
	if h.scheduler != nil {
		week, err := h.scheduler.WeekStreak(r.Context(), userID, now)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load week streak", "error", err)
		} else {
			streak = streakView{Show: true, DaysThisWeek: week.DaysThisWeek, Weeks: week.Weeks, WeekGoal: study.ActiveDaysPerWeek}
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
		day = h.learningDay(r, userID, plan, now)
		if day != nil {
			day.ShadowDue = dueCounts[drill.KindShadow]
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
		LiveAvailable:      h.aiAvailable(r.Context(), userID, ai.Live),
		RolePlayAvailable:  h.aiAvailable(r.Context(), userID, ai.RolePlay),
		ReadingAvailable:   h.hasPage("reading"),
		WordListAvailable:  h.hasPage("browse"),
		HasGrammarList:     h.hasPage("grammar"),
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
