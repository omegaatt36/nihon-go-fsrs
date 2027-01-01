package drill

import (
	"cmp"
	"context"
	"iter"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// KindSentence is the drill over a course's example sentences.
const KindSentence study.ItemKind = "sentence"

const (
	// SentenceCompose is the direction that shows a meaning and asks for the sentence.
	// Its value is stored with progress in every language.
	SentenceCompose = "zh_ja"
	// SentenceListening is the direction that plays a sentence and asks for its meaning.
	SentenceListening = "listening"
)

// SentenceQuestion asks for Answer among Options, given Prompt.
type SentenceQuestion struct {
	Sentence course.Sentence
	Prompt   string
	Answer   string
	Options  []string
}

// SentencePicker picks a sentence to compose.
func SentencePicker(ctx context.Context, s Scheduler, userID int64, now time.Time) PickFunc[course.Sentence] {
	return PoolPicker[course.Sentence](ctx, s, userID, KindSentence, SentenceCompose, now)
}

// SentenceListeningPicker picks a sentence to hear, once the learner can compose it.
func SentenceListeningPicker(ctx context.Context, s Progress, userID int64, now time.Time) PickFunc[course.Sentence] {
	return LearnedPicker[course.Sentence](ctx, s, userID, KindSentence, SentenceCompose, SentenceListening, now)
}

const sentenceShortlist = 6

// GenerateSentence asks for the sentence with answer's meaning. The wrong options come
// from book, the most similar first and from lessons already reached where possible. It
// reports false when book has too few.
func GenerateSentence(answer course.Sentence, book []course.Sentence) (SentenceQuestion, bool) {
	target := func(c course.Sentence) string { return c.Target }
	var wrong []string
	if core := sentenceCore(answer.Wrong); core != "" && core != sentenceCore(answer.Target) {
		wrong = append(wrong, answer.Wrong)
	}
	options, ok := sentenceOptions(answer, book, target, wrong...)
	return SentenceQuestion{Sentence: answer, Prompt: answer.Meaning, Answer: answer.Target, Options: options}, ok
}

// GenerateSentenceListening asks what answer means when it is heard.
func GenerateSentenceListening(answer course.Sentence, book []course.Sentence) (SentenceQuestion, bool) {
	meaning := func(c course.Sentence) string { return c.Meaning }
	options, ok := sentenceOptions(answer, book, meaning)
	return SentenceQuestion{Sentence: answer, Prompt: answer.Target, Answer: answer.Meaning, Options: options}, ok
}

type scoredSentence struct {
	text  string
	score float64
}

// CanAskSentence reports whether book has enough other sentences for GenerateSentence.
func CanAskSentence(answer course.Sentence, book []course.Sentence) bool {
	return atLeast(DistractorCount, sentenceDistractors(answer, book, func(c course.Sentence) string { return c.Target }))
}

func sentenceDistractors(answer course.Sentence, book []course.Sentence, text func(course.Sentence) string, taken ...string) iter.Seq[course.Sentence] {
	return func(yield func(course.Sentence) bool) {
		target := sentenceCore(answer.Target)
		seen := map[string]bool{sentenceCore(text(answer)): true}
		for _, t := range taken {
			seen[sentenceCore(t)] = true
		}
		for _, s := range book {
			shown := sentenceCore(text(s))
			if sentenceCore(s.Target) == target || seen[shown] || s.Meaning == answer.Meaning || (answer.Course != 0 && s.Course != answer.Course) {
				continue
			}
			seen[shown] = true
			if !yield(s) {
				return
			}
		}
	}
}

func sentenceOptions(answer course.Sentence, book []course.Sentence, text func(course.Sentence) string, distractors ...string) ([]string, bool) {
	target := sentenceCore(answer.Target)
	var earlier, later []scoredSentence
	for s := range sentenceDistractors(answer, book, text, distractors...) {
		c := scoredSentence{text: text(s), score: bigramSimilarity(target, sentenceCore(s.Target))}
		if s.Lesson <= answer.Lesson {
			earlier = append(earlier, c)
		} else {
			later = append(later, c)
		}
	}
	for _, candidates := range [][]scoredSentence{earlier, later} {
		if missing := DistractorCount - len(distractors); missing > 0 {
			distractors = append(distractors, pickSimilar(candidates, missing)...)
		}
	}
	if len(distractors) < DistractorCount {
		return nil, false
	}
	options := append(distractors[:DistractorCount:DistractorCount], text(answer))
	ShuffleOptions(options)
	return options, true
}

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

func sentenceCore(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSpace(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, s)
}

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
