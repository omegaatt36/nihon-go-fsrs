package practice

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type LessonWordQuestion struct {
	Word    course.Word
	Prompt  string
	Answer  string
	Options []string
}

func (s *Scheduler) LessonWordPicker(ctx context.Context, userID int64, now time.Time) PickFunc[course.Word] {
	return PoolPicker[course.Word](ctx, s, userID, domain.ItemLessonWord, domain.LessonWordRecall, now)
}

func (s *Scheduler) LessonWordListeningPicker(ctx context.Context, userID int64, now time.Time) PickFunc[course.Word] {
	return learnedPicker[course.Word](ctx, s, userID, domain.ItemLessonWord, domain.LessonWordRecall, domain.LessonWordListening, now)
}

func GenerateLessonWord(answer course.Word, book []course.Word) (LessonWordQuestion, bool) {
	options, ok := lessonWordOptions(answer, book, func(w course.Word) string { return w.Text })
	return LessonWordQuestion{Word: answer, Prompt: answer.Meaning, Answer: answer.Text, Options: options}, ok
}

func GenerateLessonWordListening(answer course.Word, book []course.Word) (LessonWordQuestion, bool) {
	options, ok := lessonWordOptions(answer, book, func(w course.Word) string { return w.Meaning })
	return LessonWordQuestion{Word: answer, Prompt: answer.Text, Answer: answer.Meaning, Options: options}, ok
}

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
	if len(distractors) < DistractorCount {
		return nil, false
	}
	options := append(distractors[:DistractorCount:DistractorCount], text(answer))
	ShuffleOptions(options)
	return options, true
}
