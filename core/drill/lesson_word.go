package drill

import (
	"context"
	"iter"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// KindLessonWord is the drill over the words of a course's lessons.
const KindLessonWord study.ItemKind = "lesson_word"

const (
	// LessonWordRecall is the direction that shows a meaning and asks for the word.
	LessonWordRecall = "meaning_to_word"
	// LessonWordListening is the direction that plays a word and asks for its meaning.
	LessonWordListening = "listening"
)

// LessonWordQuestion asks for Answer among Options, given Prompt.
type LessonWordQuestion struct {
	Word    course.Word
	Prompt  string
	Answer  string
	Options []string
}

// LessonWordPicker picks a word to recall.
func LessonWordPicker(ctx context.Context, s Scheduler, userID int64, now time.Time) PickFunc[course.Word] {
	return PoolPicker[course.Word](ctx, s, userID, KindLessonWord, LessonWordRecall, now)
}

// LessonWordListeningPicker picks a word to hear, once the learner can recall it.
func LessonWordListeningPicker(ctx context.Context, s Progress, userID int64, now time.Time) PickFunc[course.Word] {
	return LearnedPicker[course.Word](ctx, s, userID, KindLessonWord, LessonWordRecall, LessonWordListening, now)
}

// GenerateLessonWord asks for the word with answer's meaning. The wrong options come from
// the same course, from lessons already reached where possible. It reports false when
// book has too few.
func GenerateLessonWord(answer course.Word, book []course.Word) (LessonWordQuestion, bool) {
	options, ok := lessonWordOptions(answer, book, func(w course.Word) string { return w.Text })
	return LessonWordQuestion{Word: answer, Prompt: answer.Meaning, Answer: answer.Text, Options: options}, ok
}

// GenerateLessonWordListening asks what answer means when it is heard.
func GenerateLessonWordListening(answer course.Word, book []course.Word) (LessonWordQuestion, bool) {
	options, ok := lessonWordOptions(answer, book, func(w course.Word) string { return w.Meaning })
	return LessonWordQuestion{Word: answer, Prompt: answer.Text, Answer: answer.Meaning, Options: options}, ok
}

// CanAskLessonWord reports whether book has enough other words for GenerateLessonWord.
func CanAskLessonWord(answer course.Word, book []course.Word) bool {
	return atLeast(DistractorCount, lessonWordDistractors(answer, book, func(w course.Word) string { return w.Text }))
}

func lessonWordDistractors(answer course.Word, book []course.Word, text func(course.Word) string) iter.Seq[course.Word] {
	return func(yield func(course.Word) bool) {
		seen := map[string]bool{}
		for _, w := range book {
			key := strings.ToLower(text(w))
			if seen[key] || strings.EqualFold(w.Text, answer.Text) || w.Meaning == answer.Meaning || w.Course != answer.Course {
				continue
			}
			seen[key] = true
			if !yield(w) {
				return
			}
		}
	}
}

func lessonWordOptions(answer course.Word, book []course.Word, text func(course.Word) string) ([]string, bool) {
	var earlier, later []string
	for w := range lessonWordDistractors(answer, book, text) {
		if w.Lesson <= answer.Lesson {
			earlier = append(earlier, text(w))
		} else {
			later = append(later, text(w))
		}
	}
	rand.Shuffle(len(earlier), func(i, j int) { earlier[i], earlier[j] = earlier[j], earlier[i] })
	rand.Shuffle(len(later), func(i, j int) { later[i], later[j] = later[j], later[i] })
	distractors := append(earlier, later...)
	if len(distractors) < DistractorCount {
		return nil, false
	}
	options := append(distractors[:DistractorCount:DistractorCount], text(answer))
	ShuffleOptions(options)
	return options, true
}
