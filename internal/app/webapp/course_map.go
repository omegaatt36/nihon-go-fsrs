package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

type courseSummaryView struct {
	course.Summary
	Map  []lessonMapView
	Done int
}

type lessonMapView struct {
	Number  int
	Title   string
	Words   int
	Known   int
	State   string
	Current bool
}

const (
	lessonDone    = "done"
	lessonStarted = "started"
	lessonAhead   = "ahead"
)

func (h *Handler) courseMaps(ctx context.Context, userID int64, courses []course.Course) map[int64][]lessonMapView {
	learned, err := h.scheduler.LearnedKeys(ctx, userID, h.words.Kind)
	if err != nil {
		slog.WarnContext(ctx, "failed to load mastered words for the textbook map", "error", err)
	}
	knowsWord := progress.Words{Learned: learned, Marks: h.scheduler.MarksFor(ctx, userID)}.IsLearned
	knowsSentence := h.learnedSentences(ctx, userID)
	maps := make(map[int64][]lessonMapView, len(courses))
	for _, c := range courses {
		checks := h.lessonChecksFor(ctx, userID, c.ID)
		cells := make([]lessonMapView, 0, len(c.Lessons))
		for _, l := range c.Lessons {
			can := c.CanDo(l.Number, h.words.Key, knowsWord, knowsSentence)
			cell := lessonMapView{Number: l.Number, Title: l.Title, Words: can.Words, Known: can.Known, State: lessonAhead, Current: l.Number == c.CurrentLesson}
			switch {
			case checks[l.Number].Passed() || can.Done:
				cell.State = lessonDone
			case can.Known > 0 || can.Understood > 0:
				cell.State = lessonStarted
			}
			cells = append(cells, cell)
		}
		maps[c.ID] = cells
	}
	return maps
}
