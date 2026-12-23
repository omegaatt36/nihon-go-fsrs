package practice

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func testParticleSentences() []domain.ParticleSentence {
	levels := []domain.JLPTLevel{
		domain.LevelN5, domain.LevelN5, domain.LevelN5, domain.LevelN5,
		domain.LevelN4, domain.LevelN4, domain.LevelN3, domain.LevelN1,
	}
	particles := []string{"を", "に", "が", "は", "で", "と", "も", "へ"}
	out := make([]domain.ParticleSentence, len(levels))
	for i := range levels {
		key := string(rune('あ'+i)) + "\t" + string(rune('あ'+i))
		s := domain.ParticleSentence{
			Key:    key,
			Level:  levels[i],
			Prefix: "彼",
			Answer: particles[i],
			Suffix: "走る。",
		}
		out[i] = s
	}
	return out
}

func testParticleWords() []domain.Word {
	words := make([]domain.Word, 0, 8)
	for _, s := range testParticleSentences() {
		kanji, kana, _ := stringsCut(s.Key)
		words = append(words, domain.Word{Kanji: kanji, Kana: kana, Level: s.Level})
	}
	return words
}

func stringsCut(s string) (before, after string, ok bool) {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '\t' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func TestParticleQuizGenerateBasics(t *testing.T) {
	q := NewParticleQuiz(testParticleSentences(), testParticleWords())
	for range 200 {
		question := q.Generate(domain.SetAllWords)
		if question.Prompt == "" || question.Answer == "" {
			t.Fatal("empty prompt or answer")
		}
		if want := question.Sentence.Prefix + "◯" + question.Sentence.Suffix; question.Prompt != want {
			t.Fatalf("prompt %q does not blank the sentence (want %q)", question.Prompt, want)
		}
		if question.Sentence.Full() == "" {
			t.Fatal("empty full sentence")
		}
		if len(question.Options) != optionCount {
			t.Fatalf("got %d options, want %d", len(question.Options), optionCount)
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
			// A non-particle distractor would make the answer guessable by
			// part of speech, so every option must be a taught particle.
			valid := false
			for _, p := range domain.ParticleOptions {
				if p == opt {
					valid = true
					break
				}
			}
			if !valid {
				t.Fatalf("option %q is not a target particle", opt)
			}
		}
		if !hasAnswer {
			t.Fatalf("answer %q missing from options %v", question.Answer, question.Options)
		}
	}
}

// Core drill-integrity rule: the ◯ placeholder must not leak the blanked
// particle through Prefix or Suffix.
func TestParticleQuizPromptNeverContainsAnswer(t *testing.T) {
	q := NewParticleQuiz(testParticleSentences(), testParticleWords())
	for range 100 {
		question := q.Generate(domain.SetAllWords)
		if contains(question.Prompt, question.Answer) {
			t.Fatalf("prompt %q contains its own answer %q", question.Prompt, question.Answer)
		}
	}
}

func TestParticleQuizSetFilterWidening(t *testing.T) {
	q := NewParticleQuiz(testParticleSentences(), testParticleWords())
	// N1 alone holds one sentence: Generate widens to the whole pool rather
	// than dead-ending.
	question := q.Generate(domain.SetN1)
	if len(question.Options) != optionCount {
		t.Fatalf("widened generate returned %d options", len(question.Options))
	}
}

func TestParticleQuizFocusPicker(t *testing.T) {
	q := NewParticleQuiz(testParticleSentences(), testParticleWords())
	want := testParticleSentences()[6].ItemKey()
	for range 50 {
		question := q.Generate(domain.SetAllWords, Focus[domain.ParticleSentence](want))
		if question.Sentence.ItemKey() != want {
			t.Fatalf("focus pick ignored: got key %q, want %q", question.Sentence.ItemKey(), want)
		}
	}
	question := q.Generate(domain.SetAllWords, Focus[domain.ParticleSentence]("no\tsuch"))
	if question.Sentence.ItemKey() == "" {
		t.Fatal("fallback focus pick produced empty key")
	}
}

func contains(s, sub string) bool {
	return len(sub) > 0 && len(s) >= len(sub) && stringsIndex(s, sub) >= 0
}

func stringsIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
