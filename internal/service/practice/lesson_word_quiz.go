package practice

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// LessonWordQuestion asks for the course word that a meaning says, or for what
// a played word means. Options come from the same course.
type LessonWordQuestion struct {
	Word course.Word
	// Prompt is the meaning, or the word to play.
	Prompt  string
	Answer  string
	Options []string
}

// LessonWordPicker asks the scheduler which course word to quiz next.
func (s *Scheduler) LessonWordPicker(ctx context.Context, userID int64, now time.Time) PickFunc[course.Word] {
	return poolPicker[course.Word](ctx, s, userID, domain.ItemLessonWord, domain.LessonWordRecall, now)
}

// LessonWordListeningPicker asks the scheduler which course word to play next,
// among those learned from their meaning.
func (s *Scheduler) LessonWordListeningPicker(ctx context.Context, userID int64, now time.Time) PickFunc[course.Word] {
	return learnedPicker[course.Word](ctx, s, userID, domain.ItemLessonWord, domain.LessonWordRecall, domain.LessonWordListening, now)
}

// GenerateLessonWord builds a question that asks for answer from its meaning.
// See lessonWordOptions for book and ok.
func GenerateLessonWord(answer course.Word, book []course.Word) (LessonWordQuestion, bool) {
	options, ok := lessonWordOptions(answer, book, func(w course.Word) string { return w.Text })
	return LessonWordQuestion{Word: answer, Prompt: answer.Meaning, Answer: answer.Text, Options: options}, ok
}

// GenerateLessonWordListening builds a question that plays answer and asks
// what it means. See lessonWordOptions for book and ok.
func GenerateLessonWordListening(answer course.Word, book []course.Word) (LessonWordQuestion, bool) {
	options, ok := lessonWordOptions(answer, book, func(w course.Word) string { return w.Meaning })
	return LessonWordQuestion{Word: answer, Prompt: answer.Text, Answer: answer.Meaning, Options: options}, ok
}

// lessonWordOptions shuffles answer's text among three distractors from book,
// the words of the answer's own textbook: words from its lesson or earlier
// first, then later ones. A word with the same meaning or spelling, ignoring
// case, could be a right answer too and is left out. ok is false when there
// are fewer than three usable distractors.
func lessonWordOptions(answer course.Word, book []course.Word, text func(course.Word) string) ([]string, bool) {
	seen := map[string]bool{}
	var earlier, later []string
	for _, w := range book {
		key := strings.ToLower(text(w))
		if seen[key] || strings.EqualFold(w.Text, answer.Text) || w.Meaning == answer.Meaning || w.Course != answer.Course {
			continue
		}
		seen[key] = true
		if w.Lesson <= answer.Lesson {
			earlier = append(earlier, text(w))
		} else {
			later = append(later, text(w))
		}
	}
	rand.Shuffle(len(earlier), func(i, j int) { earlier[i], earlier[j] = earlier[j], earlier[i] })
	rand.Shuffle(len(later), func(i, j int) { later[i], later[j] = later[j], later[i] })
	distractors := append(earlier, later...)
	if len(distractors) < distractorCount {
		return nil, false
	}
	options := append(distractors[:distractorCount:distractorCount], text(answer))
	shuffleStrings(options)
	return options, true
}
