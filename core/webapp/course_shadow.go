package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

const courseShadowHref = "/ui/shadow"

type shadowLesson struct {
	id        string
	title     string
	sentences []course.Sentence
}

type shadowView struct {
	Title     string
	Sentences []shadowSentenceView
}

type shadowSentenceView struct {
	Text    string
	Meaning string
	Audio   string
}

func (h *Handler) shadowLessons(ctx context.Context, userID int64) []shadowLesson {
	series, ok := h.focusedSeries(ctx, userID)
	if !ok {
		return nil
	}
	var lessons []shadowLesson
	for _, r := range series.ReachedLessons() {
		sentences := r.Course.Sentences(r.Lesson.Number, true)
		if len(sentences) == 0 {
			continue
		}
		title := r.Course.Title
		if r.Lesson.Title != "" {
			title += " · " + r.Lesson.Title
		}
		lessons = append(lessons, shadowLesson{id: fmt.Sprintf("%d-%d", r.Course.ID, r.Lesson.Number), title: title, sentences: sentences})
	}
	return lessons
}

func sentencesByKey(lessons []shadowLesson) map[string]course.Sentence {
	sentences := map[string]course.Sentence{}
	for _, l := range lessons {
		for _, s := range l.sentences {
			sentences[s.ItemKey()] = s
		}
	}
	return sentences
}

func (h *Handler) courseShadowRound(ctx context.Context, userID int64, now time.Time, done map[string]bool) webpart.ShadowRound {
	round, _, err := h.pickShadowRound(ctx, userID, now, done)
	if err != nil {
		slog.WarnContext(ctx, "failed to pick today's shadowing sentences", "error", err)
	}
	return round
}

func (h *Handler) pickShadowRound(ctx context.Context, userID int64, now time.Time, done map[string]bool) (webpart.ShadowRound, []course.Sentence, error) {
	round := webpart.ShadowRound{ShadowHref: courseShadowHref}
	due, err := h.dueShadows(ctx, userID, now)
	if err != nil {
		return round, nil, err
	}
	seen, err := h.scheduler.IntroducedKeys(ctx, userID, drill.KindShadow)
	if err != nil {
		return round, nil, fmt.Errorf("load introduced shadowing sentences: %w", err)
	}
	lessons := h.shadowLessons(ctx, userID)
	passages := make([][]string, len(lessons))
	for i, l := range lessons {
		for _, s := range l.sentences {
			passages[i] = append(passages[i], s.ItemKey())
		}
	}
	picked, indexes, ok := drill.PickShadow(passages, due, seen, done)
	if !ok {
		return round, nil, nil
	}
	lesson := lessons[picked]
	round.Article, round.Title, round.Sentences = lesson.id, lesson.title, indexes
	sentences := make([]course.Sentence, len(indexes))
	for i, at := range indexes {
		sentences[i] = lesson.sentences[at]
	}
	return round, sentences, nil
}

func (h *Handler) dueShadows(ctx context.Context, userID int64, now time.Time) (map[string]bool, error) {
	rows, err := h.scheduler.ShadowDue(ctx, userID, now)
	if err != nil {
		return nil, fmt.Errorf("load due shadowing sentences: %w", err)
	}
	due := make(map[string]bool, len(rows))
	for _, row := range rows {
		due[row.ItemKey] = true
	}
	return due, nil
}

func (h *Handler) shadowedToday(ctx context.Context, userID int64, now time.Time) (map[string]bool, error) {
	answers, err := h.scheduler.AnswersSince(ctx, userID, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()))
	if err != nil {
		return nil, fmt.Errorf("load today's answers: %w", err)
	}
	done := map[string]bool{}
	for _, a := range answers {
		if a.ItemKind == drill.KindShadow {
			done[a.ItemKey] = true
		}
	}
	return done, nil
}

func (h *Handler) handleShadow(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx := r.Context()
	now := h.learnerLocalTime(ctx, userID, time.Now())
	view, err := h.shadowView(ctx, userID, now)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to load the sentences to shadow", err)
		return
	}
	if err := h.render(w, r, "shadow", view); err != nil {
		slog.ErrorContext(ctx, "failed to render shadowing", "error", err)
	}
}

func (h *Handler) shadowView(ctx context.Context, userID int64, now time.Time) (shadowView, error) {
	done, err := h.shadowedToday(ctx, userID, now)
	if err != nil {
		return shadowView{}, err
	}
	round, sentences, err := h.pickShadowRound(ctx, userID, now, done)
	if err != nil {
		return shadowView{}, err
	}
	view := shadowView{Title: round.Title, Sentences: []shadowSentenceView{}}
	if len(sentences) == 0 {
		due, err := h.dueShadows(ctx, userID, now)
		if err != nil {
			return shadowView{}, err
		}
		for _, l := range h.shadowLessons(ctx, userID) {
			for _, s := range l.sentences {
				if due[s.ItemKey()] {
					delete(due, s.ItemKey())
					sentences = append(sentences, s)
				}
			}
		}
	}
	for _, s := range sentences {
		view.Sentences = append(view.Sentences, shadowSentenceView{Text: s.Target, Meaning: s.Meaning, Audio: h.textbook.LineAudio(s.Target)})
	}
	return view, nil
}

func (h *Handler) handleShadowRating(w http.ResponseWriter, r *http.Request, userID int64) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	key, rating, id := r.PostFormValue("sentence"), r.PostFormValue("rating"), r.PostFormValue("attempt")
	if len(id) < 8 || len(id) > 80 || (rating != "again" && rating != "hard" && rating != "good") {
		renderError(w, r, http.StatusBadRequest, "invalid shadow rating")
		return
	}
	ctx := r.Context()
	if _, found := sentencesByKey(h.shadowLessons(ctx, userID))[key]; !found {
		renderError(w, r, http.StatusConflict, "unknown or changed sentence")
		return
	}
	now := h.learnerLocalTime(ctx, userID, time.Now())
	attempt := study.AnswerAttempt{ID: "shadow:" + id, Picked: rating}
	if err := h.scheduler.RecordAnswer(ctx, userID, drill.KindShadow, drill.ShadowRepeat, key, rating != "again", study.InputSpoken, now, attempt); err != nil {
		if webpart.RenderAnswerConflict(w, r, err) {
			return
		}
		slog.ErrorContext(ctx, "failed to record a shadowing rating", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to save answer")
		return
	}
	if err := h.render(w, r, "shadow_saved", nil); err != nil {
		slog.ErrorContext(ctx, "failed to render a shadowing rating", "error", err)
	}
}
