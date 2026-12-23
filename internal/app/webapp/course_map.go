package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// courseSummaryView is one textbook on the textbooks page, with a map of
// where the learner stands in each of its lessons.
type courseSummaryView struct {
	course.Summary
	Map []lessonMapView
	// Done counts the lessons whose state is lessonDone.
	Done int
}

// lessonMapView is one lesson's cell on a textbook's map.
type lessonMapView struct {
	Number int
	Title  string
	// Words counts the lesson's drillable words and Known those mastered or
	// marked known, as on the lesson's own page.
	Words int
	Known int
	// State is lessonDone, lessonStarted or lessonAhead; Current marks the
	// textbook's current lesson whatever its state.
	State   string
	Current bool
}

const (
	// lessonDone is a lesson whose check was passed or whose words and
	// sentences are all in hand, the same rule as the lesson milestone.
	lessonDone    = "done"
	lessonStarted = "started"
	lessonAhead   = "ahead"
)

// courseMaps measures every lesson of every course, keyed by course ID.
func (h *Handler) courseMaps(ctx context.Context, userID int64, courses []course.Course) map[int64][]lessonMapView {
	learned, err := h.scheduler.LearnedKeys(ctx, userID, domain.ItemVocab)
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
			can := c.CanDo(l.Number, domain.CourseEntryKey, knowsWord, knowsSentence)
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
