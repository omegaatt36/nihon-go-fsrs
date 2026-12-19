package practice

import (
	"cmp"
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// SentenceQuestion asks for the Japanese sentence that says a textbook
// translation. Options are Japanese sentences from the same course.
type SentenceQuestion struct {
	Sentence domain.CourseSentence
	Prompt   string
	Answer   string
	Options  []string
}

// SentencePickFunc selects, from the pool, the index of the sentence to ask.
// Out of range means nothing is eligible.
type SentencePickFunc func(pool []domain.CourseSentence) int

// FocusSentencePicker selects the sentence whose ItemKey equals key. Used by
// retry links and the review queue.
func FocusSentencePicker(key string) SentencePickFunc {
	return func(pool []domain.CourseSentence) int {
		for i, s := range pool {
			if s.ItemKey() == key {
				return i
			}
		}
		return -1
	}
}

// SentencePicker asks the scheduler which sentence to quiz next.
func (s *Scheduler) SentencePicker(ctx context.Context, userID int64, now time.Time) SentencePickFunc {
	return func(pool []domain.CourseSentence) int {
		keys := make([]string, len(pool))
		for i, c := range pool {
			keys[i] = c.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemSentence, domain.SentenceCompose, keys, now))
	}
}

// sentenceShortlist is how many of the most similar sentences the three
// distractors are drawn from, so a lesson's sentences do not always meet the
// same three rivals.
const sentenceShortlist = 6

// GenerateSentence builds a question for answer. A saved correction's Wrong,
// what the learner once said, is always an option. The other distractors come
// from course, the sentences of the answer's own textbook (any sentence for a
// correction, whose Course is 0): those from its lesson or earlier first, most
// similar to the answer first, so the choice turns on grammar rather than on
// which nouns appear. ok is false when there are fewer than three usable
// distractors.
func GenerateSentence(answer domain.CourseSentence, course []domain.CourseSentence) (SentenceQuestion, bool) {
	distractors := sentenceDistractors(answer, course)
	if len(distractors) < distractorCount {
		return SentenceQuestion{}, false
	}
	options := append(distractors[:distractorCount:distractorCount], answer.Target)
	shuffleStrings(options)
	return SentenceQuestion{Sentence: answer, Prompt: answer.Meaning, Answer: answer.Target, Options: options}, true
}

type scoredSentence struct {
	text  string
	score float64
}

func sentenceDistractors(answer domain.CourseSentence, course []domain.CourseSentence) []string {
	target := sentenceCore(answer.Target)
	seen := map[string]bool{target: true}
	var out []string
	if wrong := sentenceCore(answer.Wrong); wrong != "" && !seen[wrong] {
		seen[wrong] = true
		out = append(out, answer.Wrong)
	}
	var earlier, later []scoredSentence
	for _, s := range course {
		core := sentenceCore(s.Target)
		// A sentence with the same translation could be a correct answer too.
		if seen[core] || s.Meaning == answer.Meaning || (answer.Course != 0 && s.Course != answer.Course) {
			continue
		}
		seen[core] = true
		c := scoredSentence{text: s.Target, score: bigramSimilarity(target, core)}
		if s.Lesson <= answer.Lesson {
			earlier = append(earlier, c)
		} else {
			later = append(later, c)
		}
	}
	out = append(out, pickSimilar(earlier, distractorCount-len(out))...)
	if len(out) < distractorCount {
		out = append(out, pickSimilar(later, distractorCount-len(out))...)
	}
	return out
}

// pickSimilar draws n texts at random from the sentenceShortlist most similar candidates.
func pickSimilar(candidates []scoredSentence, n int) []string {
	rand.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	slices.SortStableFunc(candidates, func(a, b scoredSentence) int { return cmp.Compare(b.score, a.score) })
	short := candidates[:min(len(candidates), max(n, sentenceShortlist))]
	rand.Shuffle(len(short), func(i, j int) { short[i], short[j] = short[j], short[i] })
	out := make([]string, 0, n)
	for _, c := range short[:min(n, len(short))] {
		out = append(out, c.text)
	}
	return out
}

// sentenceCore drops punctuation and spaces, so 「はい。」 and 「はい」 count as one sentence.
func sentenceCore(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSpace(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, s)
}

// bigramSimilarity is the Dice coefficient of two strings' character bigrams.
func bigramSimilarity(a, b string) float64 {
	x, y := bigrams(a), bigrams(b)
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	counts := map[string]int{}
	for _, g := range x {
		counts[g]++
	}
	shared := 0
	for _, g := range y {
		if counts[g] > 0 {
			counts[g]--
			shared++
		}
	}
	return 2 * float64(shared) / float64(len(x)+len(y))
}

func bigrams(s string) []string {
	r := []rune(s)
	if len(r) < 2 {
		return nil
	}
	out := make([]string, 0, len(r)-1)
	for i := 0; i+1 < len(r); i++ {
		out = append(out, string(r[i:i+2]))
	}
	return out
}
