package practice

import (
	"maps"
	"math/rand/v2"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// MockSection names one part of a mock exam. The parts follow the JLPT
// language-knowledge paper, limited to the kinds of question the drills can
// build from their data.
type MockSection string

const (
	// MockKanjiReading asks the reading of a word written in kanji (漢字読み).
	MockKanjiReading MockSection = "kanji_reading"
	// MockOrthography asks which kanji spelling matches a reading (表記).
	MockOrthography MockSection = "orthography"
	// MockContext asks which word fills a sentence's blank (文脈規定).
	MockContext MockSection = "context"
	// MockGrammar asks which particle fills a sentence's blank (文法形式の判断).
	MockGrammar MockSection = "grammar"
)

// MockSectionPlan is one section and how many questions it asks.
type MockSectionPlan struct {
	Section MockSection
	Count   int
}

// MockPlan is the exam layout, in order. The counts follow the size of the
// matching parts of the N5 paper.
var MockPlan = []MockSectionPlan{
	{MockKanjiReading, 7},
	{MockOrthography, 5},
	{MockContext, 6},
	{MockGrammar, 9},
}

// MockQuestion is one four-choice exam question. Kind, Key and Direction
// point at the drill item it came from, so a missed question can link back
// to that drill.
type MockQuestion struct {
	Section   MockSection
	Prompt    string
	Answer    string
	Options   []string
	Kind      study.ItemKind
	Key       string
	Direction string
	Word      domain.Word
}

// MockExam is a built exam: the questions in section order.
type MockExam struct {
	Set       domain.WordSet
	Questions []MockQuestion
}

// MockExamBuilder assembles mock exams from the drill engines. Sentence
// sections need the cloze and particle tables, which only a data pack
// provides, so they are left out when those engines are nil.
type MockExamBuilder struct {
	words     *WordQuiz
	cloze     *ClozeQuiz
	particles *ParticleQuiz
	// onByChar maps a kanji to its on readings, so a fake spelling can swap
	// in a kanji that sounds the same, the trap the real 表記 part sets.
	onByChar  map[string][]string
	charsByOn map[string][]string
}

// NewMockExamBuilder returns a builder over the given engines. words is
// required; the others may be nil.
func NewMockExamBuilder(words *WordQuiz, cloze *ClozeQuiz, particles *ParticleQuiz, kanji []domain.Kanji) *MockExamBuilder {
	b := &MockExamBuilder{words: words, cloze: cloze, particles: particles, onByChar: map[string][]string{}, charsByOn: map[string][]string{}}
	for _, k := range kanji {
		if !domain.IsKanjiChar(k.Char) {
			continue
		}
		for _, on := range k.OnReadings() {
			b.onByChar[k.Char] = append(b.onByChar[k.Char], on)
			if !slices.Contains(b.charsByOn[on], k.Char) {
				b.charsByOn[on] = append(b.charsByOn[on], k.Char)
			}
		}
	}
	return b
}

// Build returns a fresh exam for set. A section whose data is missing or too
// small is left out, so the exam may be shorter than MockPlan.
func (b *MockExamBuilder) Build(set domain.WordSet) MockExam {
	if !set.Valid() || set == domain.SetAllWords {
		set = domain.SetN5
	}
	exam := MockExam{Set: set}
	// A word asked in one vocabulary section is not asked again in the next.
	used := map[string]bool{}
	for _, plan := range MockPlan {
		var questions []MockQuestion
		switch plan.Section {
		case MockKanjiReading:
			questions = b.kanjiReading(set, plan.Count, used)
		case MockOrthography:
			questions = b.orthography(set, plan.Count, used)
		case MockContext:
			questions = b.context(set, plan.Count)
		case MockGrammar:
			questions = b.grammar(set, plan.Count)
		}
		exam.Questions = append(exam.Questions, questions...)
	}
	return exam
}

// unusedWordPicker picks a random pool word whose key is not in used, or -1.
// Like the exam's other pickers it reads no progress, so it never fails.
func unusedWordPicker(used map[string]bool) PickFunc[domain.Word] {
	return func(pool []domain.Word) (int, error) {
		free := make([]int, 0, len(pool))
		for i, w := range pool {
			if !used[w.ItemKey()] {
				free = append(free, i)
			}
		}
		if len(free) == 0 {
			return -1, nil
		}
		return free[rand.IntN(len(free))], nil
	}
}

func (b *MockExamBuilder) kanjiReading(set domain.WordSet, n int, used map[string]bool) []MockQuestion {
	if b.words == nil {
		return nil
	}
	tried := maps.Clone(used)
	if tried == nil {
		tried = map[string]bool{}
	}
	out := make([]MockQuestion, 0, n)
	for len(out) < n {
		q, ok, _ := b.words.GeneratePlanned(domain.WordKanjiReading, set, nil, unusedWordPicker(tried))
		if !ok {
			break
		}
		tried[q.Word.ItemKey()] = true
		// A stem-only question needs the drill's highlight to make sense, so
		// the exam asks a word whose whole reading is the answer.
		if q.StemOnly {
			continue
		}
		if used != nil {
			used[q.Word.ItemKey()] = true
		}
		out = append(out, MockQuestion{
			Section: MockKanjiReading, Prompt: q.Prompt, Answer: q.Answer, Options: q.Options,
			Kind: domain.ItemVocab, Key: q.Word.ItemKey(), Direction: string(domain.WordKanjiReading), Word: q.Word,
		})
	}
	return out
}

func (b *MockExamBuilder) orthography(set domain.WordSet, n int, used map[string]bool) []MockQuestion {
	if b.words == nil {
		return nil
	}
	pool := filterHasKanji(filterWordsBySet(b.words.words, set))
	spellings := map[string][]string{}
	for _, w := range b.words.words {
		spellings[w.Kana] = append(spellings[w.Kana], w.Kanji)
		spellings[w.Kana] = append(spellings[w.Kana], w.Alts...)
	}
	// Swapped-in kanji come from the same level's words, so a fake spelling
	// does not stand out by using a kanji the learner has never met.
	var chars []string
	for _, w := range pool {
		for _, r := range w.Kanji {
			if c := string(r); domain.IsKanjiChar(c) && !slices.Contains(chars, c) {
				chars = append(chars, c)
			}
		}
	}
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })

	out := make([]MockQuestion, 0, n)
	for _, w := range pool {
		if len(out) >= n {
			break
		}
		if used[w.ItemKey()] {
			continue
		}
		fakes := b.fakeSpellings(w, chars, spellings[w.Kana])
		if len(fakes) < distractorCount {
			continue
		}
		used[w.ItemKey()] = true
		options := append(fakes[:distractorCount:distractorCount], w.Kanji)
		shuffleStrings(options)
		out = append(out, MockQuestion{
			Section: MockOrthography, Prompt: w.Kana, Answer: w.Kanji, Options: options,
			Kind: domain.ItemVocab, Key: w.ItemKey(), Direction: string(domain.WordMeaningReading), Word: w,
		})
	}
	return out
}

// fakeSpellings returns spellings of w with one kanji swapped for another
// from chars, sound-alike kanji first. None of them is a real spelling of w's reading,
// so exactly one option stays correct.
func (b *MockExamBuilder) fakeSpellings(w domain.Word, chars, real []string) []string {
	runes := []rune(w.Kanji)
	type swap struct {
		pos  int
		char string
	}
	var near, far []swap
	for pos, r := range runes {
		c := string(r)
		if !domain.IsKanjiChar(c) {
			continue
		}
		var alike []string
		for _, on := range b.onByChar[c] {
			for _, other := range b.charsByOn[on] {
				if other != c && slices.Contains(chars, other) && !slices.Contains(alike, other) {
					alike = append(alike, other)
				}
			}
		}
		for _, other := range alike {
			near = append(near, swap{pos, other})
		}
		for _, other := range chars {
			if other != c && !slices.Contains(alike, other) {
				far = append(far, swap{pos, other})
			}
		}
	}
	rand.Shuffle(len(near), func(i, j int) { near[i], near[j] = near[j], near[i] })
	rand.Shuffle(len(far), func(i, j int) { far[i], far[j] = far[j], far[i] })

	out := make([]string, 0, distractorCount)
	for _, s := range append(near, far...) {
		if len(out) >= distractorCount {
			break
		}
		spelled := slices.Clone(runes)
		spelled[s.pos] = []rune(s.char)[0]
		text := string(spelled)
		if text == w.Kanji || slices.Contains(real, text) || slices.Contains(out, text) {
			continue
		}
		out = append(out, text)
	}
	return out
}

func (b *MockExamBuilder) context(set domain.WordSet, n int) []MockQuestion {
	if b.cloze == nil {
		return nil
	}
	pool := b.cloze.filterBySet(set)
	if len(pool) < optionCount {
		return nil
	}
	// Two sentences that differ only in the blank would read as the same
	// question, so a prompt is asked once.
	used := map[string]bool{}
	out := make([]MockQuestion, 0, n)
	for len(out) < n {
		q, ok, _ := b.cloze.GeneratePlanned(set, func(pool []domain.ClozeSentence) (int, error) {
			free := make([]int, 0, len(pool))
			for i, s := range pool {
				if !used[s.Prompt()] {
					free = append(free, i)
				}
			}
			if len(free) == 0 {
				return -1, nil
			}
			return free[rand.IntN(len(free))], nil
		})
		if !ok {
			break
		}
		used[q.Prompt] = true
		out = append(out, MockQuestion{
			Section: MockContext, Prompt: q.Prompt, Answer: q.Answer, Options: q.Options,
			Kind: domain.ItemCloze, Key: q.Sentence.ItemKey(), Direction: domain.ClozeFill, Word: q.Word,
		})
	}
	return out
}

func (b *MockExamBuilder) grammar(set domain.WordSet, n int) []MockQuestion {
	if b.particles == nil {
		return nil
	}
	pool := b.particles.filterBySet(set)
	if len(pool) < optionCount {
		return nil
	}
	used := map[string]bool{}
	out := make([]MockQuestion, 0, n)
	for len(out) < n {
		q, ok, _ := b.particles.GeneratePlanned(set, func(pool []domain.ParticleSentence) (int, error) {
			free := make([]int, 0, len(pool))
			for i, s := range pool {
				if !used[s.Prompt()] {
					free = append(free, i)
				}
			}
			if len(free) == 0 {
				return -1, nil
			}
			return free[rand.IntN(len(free))], nil
		})
		if !ok {
			break
		}
		used[q.Prompt] = true
		out = append(out, MockQuestion{
			Section: MockGrammar, Prompt: q.Prompt, Answer: q.Answer, Options: q.Options,
			Kind: domain.ItemParticle, Key: q.Sentence.ItemKey(), Direction: domain.ParticleFill, Word: q.Word,
		})
	}
	return out
}
