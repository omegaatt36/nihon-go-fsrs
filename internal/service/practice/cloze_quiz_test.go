package practice

import (
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func testClozeSentences() []domain.ClozeSentence {
	levels := []domain.JLPTLevel{
		domain.LevelN5, domain.LevelN5, domain.LevelN5, domain.LevelN5,
		domain.LevelN4, domain.LevelN4, domain.LevelN3, domain.LevelN1,
	}
	out := make([]domain.ClozeSentence, len(levels))
	for i := range levels {
		kanji, kana := string(rune('食'+i)), string(rune('あ'+i))+"べる"
		s := domain.ClozeSentence{
			Key:        kanji + "\t" + kana,
			Level:      levels[i],
			Prefix:     "毎朝パンを",
			Answer:     kanji,
			Suffix:     "ます。",
			KanjiBlank: true,
		}
		out[i] = s
	}
	return out
}

func testClozeWords() []domain.Word {
	words := make([]domain.Word, 0, 8)
	for _, s := range testClozeSentences() {
		kanji, kana, _ := strings.Cut(s.Key, "\t")
		words = append(words, domain.Word{Kanji: kanji, Kana: kana, Level: s.Level})
	}
	return words
}

func TestClozeQuizGenerateBasics(t *testing.T) {
	q := NewClozeQuiz(testClozeSentences(), testClozeWords())
	for range 200 {
		question := q.Generate(domain.SetAllWords)
		if question.Prompt == "" || question.Answer == "" {
			t.Fatal("empty prompt or answer")
		}
		if want := question.Sentence.Prefix + "◯" + question.Sentence.Suffix; question.Prompt != want {
			t.Fatalf("prompt %q does not blank the sentence (want %q)", question.Prompt, want)
		}
		if len(question.Options) != optionCount {
			t.Fatalf("got %d options, want %d", len(question.Options), optionCount)
		}
		if len(question.Accepted) == 0 || question.Accepted[0] != question.Answer {
			t.Fatalf("accepted %v does not lead with answer %q", question.Accepted, question.Answer)
		}
		if question.Answer == question.Word.Kanji && question.Word.Kana != question.Answer && !slices.Contains(question.Accepted, question.Word.Kana) {
			t.Fatalf("accepted %v omits the reading %q of a blank written as the kanji headword", question.Accepted, question.Word.Kana)
		}
		seen := map[string]struct{}{}
		hasAnswer := false
		for _, opt := range question.Options {
			if _, dup := seen[opt]; dup {
				t.Fatalf("duplicate option %q in %v", opt, question.Options)
			}
			seen[opt] = struct{}{}
			if opt == question.Answer {
				hasAnswer = true
			}
		}
		if !hasAnswer {
			t.Fatalf("answer %q missing from options %v", question.Answer, question.Options)
		}
	}
}

// Core drill-integrity rule: the ◯ placeholder must not leak the blanked
// headword through Prefix or Suffix.
func TestClozeQuizPromptNeverContainsAnswer(t *testing.T) {
	q := NewClozeQuiz(testClozeSentences(), testClozeWords())
	for range 100 {
		question := q.Generate(domain.SetAllWords)
		if strings.Contains(question.Prompt, question.Answer) {
			t.Fatalf("prompt %q contains its own answer %q", question.Prompt, question.Answer)
		}
	}
}

func TestClozeQuizSetFilterWidening(t *testing.T) {
	q := NewClozeQuiz(testClozeSentences(), testClozeWords())
	// N1 alone holds one sentence: Generate widens to the whole pool rather
	// than dead-ending.
	question := q.Generate(domain.SetN1)
	if len(question.Options) != optionCount {
		t.Fatalf("widened generate returned %d options", len(question.Options))
	}
}

func TestClozeQuizFocusPicker(t *testing.T) {
	q := NewClozeQuiz(testClozeSentences(), testClozeWords())
	want := testClozeSentences()[6].ItemKey()
	for range 50 {
		question := q.Generate(domain.SetAllWords, Focus[domain.ClozeSentence](want))
		if question.Sentence.ItemKey() != want {
			t.Fatalf("focus pick ignored: got key %q, want %q", question.Sentence.ItemKey(), want)
		}
	}
	question := q.Generate(domain.SetAllWords, Focus[domain.ClozeSentence]("no\tsuch"))
	if question.Sentence.ItemKey() == "" {
		t.Fatal("fallback focus pick produced empty key")
	}
}

func TestClozeQuizDistractorScriptMatchesBlank(t *testing.T) {
	kanaSentence := domain.ClozeSentence{
		Key:    "ひらがな\tひらがな",
		Level:  domain.LevelN5,
		Prefix: "これは",
		Answer: "ひらがな",
		Suffix: "です。",
	}
	q := NewClozeQuiz(
		append(testClozeSentences(), kanaSentence),
		append(testClozeWords(), domain.Word{Kanji: "ひらがな", Kana: "ひらがな", Level: domain.LevelN5}),
	)
	for range 100 {
		question := q.Generate(domain.SetAllWords, Focus[domain.ClozeSentence](kanaSentence.ItemKey()))
		if question.Answer != "ひらがな" {
			t.Fatalf("answer %q, want the kana blank", question.Answer)
		}
		// A kanji-spelled distractor next to a kana blank would be eliminable
		// by script alone, so every distractor must render in kana.
		for _, opt := range question.Options {
			if opt == question.Answer {
				continue
			}
			for _, r := range opt {
				if r >= 'ぁ' && r <= 'ゟ' {
					continue
				}
				t.Fatalf("option %q is not hiragana like the blanked form", opt)
			}
		}
	}
}

func TestClozeQuizReturnsFalseWhenDistractorsAreInsufficient(t *testing.T) {
	sentences := []domain.ClozeSentence{
		{Key: "食\tたべる", Level: domain.LevelN5, Prefix: "パンを", Answer: "食", Suffix: "1。", KanjiBlank: true},
		{Key: "食\tたべる", Level: domain.LevelN5, Prefix: "パンを", Answer: "食", Suffix: "2。", KanjiBlank: true},
		{Key: "飲\tのむ", Level: domain.LevelN5, Prefix: "水を", Answer: "飲", Suffix: "3。", KanjiBlank: true},
		{Key: "飲\tのむ", Level: domain.LevelN5, Prefix: "水を", Answer: "飲", Suffix: "4。", KanjiBlank: true},
	}
	words := []domain.Word{
		{Kanji: "食", Kana: "たべる", Level: domain.LevelN5},
		{Kanji: "飲", Kana: "のむ", Level: domain.LevelN5},
	}
	q := NewClozeQuiz(sentences, words)
	if _, ok, err := q.GeneratePlanned(domain.SetN5, Focus[domain.ClozeSentence]("食\tたべる")); ok || err != nil {
		t.Fatal("expected GeneratePlanned to return ok=false when fewer than 3 distractors exist")
	}
}
