package drill

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// KindLessonCloze is the drill that leaves a lesson's word out of a sentence of the course.
const KindLessonCloze study.ItemKind = "lesson_cloze"

// LessonClozeFill is the one direction of KindLessonCloze.
const LessonClozeFill = "fill"

// Gap is a sentence with a word left out.
type Gap struct {
	Sentence course.Sentence
	Before   string
	Blank    string
	After    string
	form     string
}

// LessonCloze is a word with the sentences that can ask it.
type LessonCloze struct {
	course.Word
	Gaps []Gap
}

// Gap finds the sentence with this text around the word.
func (c LessonCloze) Gap(before, after string) (Gap, bool) {
	i := slices.IndexFunc(c.Gaps, func(g Gap) bool { return g.Before == before && g.After == after })
	if i < 0 {
		return Gap{}, false
	}
	return c.Gaps[i], true
}

// LessonClozeQuestion asks for the word left out of Gap.
type LessonClozeQuestion struct {
	Word    course.Word
	Gap     Gap
	Options []string
}

// ClozeBook holds the words of a course that one of its sentences can ask.
type ClozeBook struct {
	items  []LessonCloze
	choice []clozeChoice
}

type clozeChoice struct {
	word   course.Word
	text   string
	form   string
	senses []string
}

// NewClozeBook looks for the words in the sentences of their own lesson and of earlier ones, in
// every form the language gives them. A sentence needs enough wrong options of the same form.
func NewClozeBook(c course.Course, forms func(word string) []course.WordForm) ClozeBook {
	words := c.Words(c.LastLesson(), false)
	index := map[string][]indexedForm{}
	for i, w := range words {
		for _, f := range forms(w.Text) {
			if tokens := wordTokens(f.Text); len(tokens) > 0 {
				first := strings.ToLower(tokens[0].text)
				index[first] = append(index[first], indexedForm{word: i, form: f.Name, tokens: tokens})
			}
		}
	}
	gaps, inflected := make([][]Gap, len(words)), make([][]Gap, len(words))
	for _, s := range c.Sentences(c.LastLesson(), false) {
		for i, g := range sentenceGaps(s, index) {
			if g.form != "" {
				inflected[i] = append(inflected[i], g)
			}
			if s.Lesson <= words[i].Lesson {
				gaps[i] = append(gaps[i], g)
			}
		}
	}

	var b ClozeBook
	for i, w := range words {
		senses := wordSenses(w.Meaning)
		b.choice = append(b.choice, clozeChoice{word: w, text: w.Text, senses: senses})
		seen := map[string]bool{}
		for _, g := range inflected[i] {
			if text := strings.ToLower(g.Blank); !seen[text] {
				seen[text] = true
				b.choice = append(b.choice, clozeChoice{word: w, text: text, form: g.form, senses: senses})
			}
		}
	}
	for i, w := range words {
		askable := slices.DeleteFunc(gaps[i], func(g Gap) bool { return len(b.wrong(w, g, DistractorCount)) < DistractorCount })
		if len(askable) > 0 {
			b.items = append(b.items, LessonCloze{Word: w, Gaps: askable})
		}
	}
	return b
}

// Items lists the words of the lessons up to through, or of that lesson only.
func (b ClozeBook) Items(through int, only bool) []LessonCloze {
	var out []LessonCloze
	for _, item := range b.items {
		if item.Lesson == through || (!only && item.Lesson < through) {
			out = append(out, item)
		}
	}
	return out
}

// Ask leaves the word out of one of its sentences. The wrong options have the same form, and come
// from the same part of speech and from lessons already reached where possible.
func (b ClozeBook) Ask(item LessonCloze) (LessonClozeQuestion, bool) {
	if len(item.Gaps) == 0 {
		return LessonClozeQuestion{}, false
	}
	g := item.Gaps[rand.IntN(len(item.Gaps))]
	wrong := b.wrong(item.Word, g, len(b.choice))
	if len(wrong) < DistractorCount {
		return LessonClozeQuestion{}, false
	}
	rand.Shuffle(len(wrong), func(i, j int) { wrong[i], wrong[j] = wrong[j], wrong[i] })
	slices.SortStableFunc(wrong, func(x, y clozeChoice) int { return x.distance(item.Word) - y.distance(item.Word) })
	options := []string{g.Blank}
	for _, c := range wrong[:DistractorCount] {
		options = append(options, matchCase(c.text, g))
	}
	ShuffleOptions(options)
	return LessonClozeQuestion{Word: item.Word, Gap: g, Options: options}, true
}

// LessonClozePicker picks a word to fill in.
func LessonClozePicker(ctx context.Context, s Scheduler, userID int64, now time.Time) PickFunc[LessonCloze] {
	return PoolPicker[LessonCloze](ctx, s, userID, KindLessonCloze, LessonClozeFill, now)
}

func (c clozeChoice) distance(answer course.Word) int {
	d := 0
	if c.word.POS != answer.POS {
		d += 2
	}
	if c.word.Lesson > answer.Lesson {
		d++
	}
	return d
}

func (b ClozeBook) wrong(answer course.Word, g Gap, limit int) []clozeChoice {
	var out []clozeChoice
	seen := map[string]bool{strings.ToLower(g.Blank): true}
	for _, c := range b.choice {
		if len(out) == limit {
			break
		}
		if c.form != g.form || c.word.Text == answer.Text {
			continue
		}
		key := strings.ToLower(c.text)
		if seen[key] || c.fits(answer, g) {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

func (c clozeChoice) fits(answer course.Word, g Gap) bool {
	return slices.ContainsFunc(c.senses, func(sense string) bool {
		return strings.Contains(g.Sentence.Meaning, sense) || strings.Contains(answer.Meaning, sense)
	})
}

func wordSenses(meaning string) []string {
	var outside strings.Builder
	depth := 0
	for _, r := range meaning {
		switch r {
		case '(', '（':
			depth++
		case ')', '）':
			depth--
		default:
			if depth <= 0 {
				outside.WriteRune(r)
			}
		}
	}
	var out []string
	for _, sense := range strings.FieldsFunc(outside.String(), func(r rune) bool { return strings.ContainsRune(";；,，、/／", r) }) {
		if sense = strings.TrimSpace(sense); sense != "" {
			out = append(out, sense)
		}
	}
	return out
}

func matchCase(option string, g Gap) string {
	first, _ := utf8.DecodeRuneInString(g.Blank)
	if strings.TrimFunc(g.Before, unicode.IsPunct) != "" || !unicode.IsUpper(first) {
		return option
	}
	r, size := utf8.DecodeRuneInString(option)
	return string(unicode.ToUpper(r)) + option[size:]
}

type indexedForm struct {
	word   int
	form   string
	tokens []token
}

type token struct {
	text       string
	start, end int
}

func sentenceGaps(s course.Sentence, index map[string][]indexedForm) map[int]Gap {
	tokens := wordTokens(s.Target)
	found, count := map[int]Gap{}, map[int]int{}
	for at := range tokens {
		for _, f := range index[strings.ToLower(tokens[at].text)] {
			end, ok := f.endsAt(s.Target, tokens[at:])
			if !ok {
				continue
			}
			start := tokens[at].start
			found[f.word] = Gap{Sentence: s, Before: s.Target[:start], Blank: s.Target[start:end], After: s.Target[end:], form: f.form}
			count[f.word]++
		}
	}
	for word, n := range count {
		if n > 1 {
			delete(found, word)
		}
	}
	return found
}

func (f indexedForm) endsAt(text string, tokens []token) (int, bool) {
	if len(f.tokens) > len(tokens) {
		return 0, false
	}
	for i, want := range f.tokens {
		if !strings.EqualFold(tokens[i].text, want.text) || i > 0 && text[tokens[i-1].end:tokens[i].start] != " " {
			return 0, false
		}
	}
	return tokens[len(f.tokens)-1].end, true
}

func wordTokens(text string) []token {
	var out []token
	start := -1
	add := func(end int) {
		if start >= 0 {
			word := strings.TrimRight(text[start:end], "'’-")
			out = append(out, token{text: word, start: start, end: start + len(word)})
			start = -1
		}
	}
	for i, r := range text {
		letter := unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
		switch {
		case letter && start < 0:
			start = i
		case !letter && !strings.ContainsRune("'’-", r):
			add(i)
		}
	}
	add(len(text))
	return out
}
