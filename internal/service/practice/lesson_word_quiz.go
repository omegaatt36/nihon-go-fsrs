package practice

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// LessonWordQuestion asks for the course word that a meaning says. Options
// are words from the same course.
type LessonWordQuestion struct {
	Word    domain.CourseWord
	Prompt  string
	Answer  string
	Options []string
}

// LessonWordPickFunc selects, from the pool, the index of the word to ask.
// Out of range means nothing is eligible.
type LessonWordPickFunc func(pool []domain.CourseWord) (int, error)

// FocusLessonWordPicker selects the word whose ItemKey equals key. Used by
// retry links and the review queue.
func FocusLessonWordPicker(key string) LessonWordPickFunc {
	return func(pool []domain.CourseWord) (int, error) {
		for i, w := range pool {
			if w.ItemKey() == key {
				return i, nil
			}
		}
		return -1, nil
	}
}

// LessonWordPicker asks the scheduler which course word to quiz next.
func (s *Scheduler) LessonWordPicker(ctx context.Context, userID int64, now time.Time) LessonWordPickFunc {
	return poolPicker[domain.CourseWord](ctx, s, userID, domain.ItemLessonWord, domain.LessonWordRecall, now)
}

// GenerateLessonWord builds a question for answer. The distractors come from
// course, the words of the answer's own textbook: words from its lesson or
// earlier first, then later ones. A word with the same meaning or spelling,
// ignoring case, could be a right answer too and is left out. ok is false
// when there are fewer than three usable distractors.
func GenerateLessonWord(answer domain.CourseWord, course []domain.CourseWord) (LessonWordQuestion, bool) {
	seen := map[string]bool{strings.ToLower(answer.Text): true}
	var earlier, later []string
	for _, w := range course {
		key := strings.ToLower(w.Text)
		if seen[key] || w.Meaning == answer.Meaning || w.Course != answer.Course {
			continue
		}
		seen[key] = true
		if w.Lesson <= answer.Lesson {
			earlier = append(earlier, w.Text)
		} else {
			later = append(later, w.Text)
		}
	}
	rand.Shuffle(len(earlier), func(i, j int) { earlier[i], earlier[j] = earlier[j], earlier[i] })
	rand.Shuffle(len(later), func(i, j int) { later[i], later[j] = later[j], later[i] })
	distractors := append(earlier, later...)
	if len(distractors) < distractorCount {
		return LessonWordQuestion{}, false
	}
	options := append(distractors[:distractorCount:distractorCount], answer.Text)
	shuffleStrings(options)
	return LessonWordQuestion{Word: answer, Prompt: answer.Meaning, Answer: answer.Text, Options: options}, true
}
