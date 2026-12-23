package practice

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// SentenceQuestion asks for the Japanese sentence that says a textbook
// translation, or for the translation of a sentence that is played. Options
// come from the same course.
type SentenceQuestion struct {
	Sentence domain.CourseSentence
	// Prompt is the translation, or the sentence to play.
	Prompt  string
	Answer  string
	Options []string
}

// SentencePicker asks the scheduler which sentence to quiz next.
func (s *Scheduler) SentencePicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.CourseSentence] {
	return poolPicker[domain.CourseSentence](ctx, s, userID, domain.ItemSentence, domain.SentenceCompose, now)
}

// ListeningPicker asks the scheduler which sentence to play next, among those
// learned from their translation: a sentence the learner cannot read yet is
// not one to catch by ear.
func (s *Scheduler) ListeningPicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.CourseSentence] {
	return func(pool []domain.CourseSentence) (int, error) {
		learned, err := s.LearnedKeysIn(ctx, userID, domain.ItemSentence, domain.SentenceCompose)
		if err != nil {
			return -1, fmt.Errorf("load learned sentences: %w", err)
		}
		keep := func(c domain.CourseSentence) bool {
			_, ok := learned[c.ItemKey()]
			return ok
		}
		return onlyPick(keep, poolPicker[domain.CourseSentence](ctx, s, userID, domain.ItemSentence, domain.SentenceListening, now))(pool)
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
	target := func(c domain.CourseSentence) string { return c.Target }
	var wrong []string
	if core := sentenceCore(answer.Wrong); core != "" && core != sentenceCore(answer.Target) {
		wrong = append(wrong, answer.Wrong)
	}
	options, ok := sentenceOptions(answer, course, target, wrong...)
	return SentenceQuestion{Sentence: answer, Prompt: answer.Meaning, Answer: answer.Target, Options: options}, ok
}

// GenerateListening builds a question that plays answer and asks for its
// translation. The other options are the translations of the sentences
// GenerateSentence would offer, so similar sounds have to be told apart.
func GenerateListening(answer domain.CourseSentence, course []domain.CourseSentence) (SentenceQuestion, bool) {
	meaning := func(c domain.CourseSentence) string { return c.Meaning }
	options, ok := sentenceOptions(answer, course, meaning)
	return SentenceQuestion{Sentence: answer, Prompt: answer.Target, Answer: answer.Meaning, Options: options}, ok
}

type scoredSentence struct {
	text  string
	score float64
}

// sentenceOptions shuffles answer's text among three distractors: those given,
// then the texts of course's other sentences. ok is false when there are too few.
func sentenceOptions(answer domain.CourseSentence, course []domain.CourseSentence, text func(domain.CourseSentence) string, distractors ...string) ([]string, bool) {
	target := sentenceCore(answer.Target)
	seen := map[string]bool{sentenceCore(text(answer)): true}
	for _, d := range distractors {
		seen[sentenceCore(d)] = true
	}
	var earlier, later []scoredSentence
	for _, s := range course {
		core, shown := sentenceCore(s.Target), sentenceCore(text(s))
		// A sentence with the same translation could be a correct answer too.
		if core == target || seen[shown] || s.Meaning == answer.Meaning || (answer.Course != 0 && s.Course != answer.Course) {
			continue
		}
		seen[shown] = true
		c := scoredSentence{text: text(s), score: bigramSimilarity(target, core)}
		if s.Lesson <= answer.Lesson {
			earlier = append(earlier, c)
		} else {
			later = append(later, c)
		}
	}
	for _, candidates := range [][]scoredSentence{earlier, later} {
		if missing := distractorCount - len(distractors); missing > 0 {
			distractors = append(distractors, pickSimilar(candidates, missing)...)
		}
	}
	if len(distractors) < distractorCount {
		return nil, false
	}
	options := append(distractors[:distractorCount:distractorCount], text(answer))
	shuffleStrings(options)
	return options, true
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
