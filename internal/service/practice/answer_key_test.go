package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// Every generated question must be reproducible from the identity the client
// sends back, or grading against the catalog would mark a right answer wrong.
func TestAnswerReproducesGeneratedQuestions(t *testing.T) {
	const draws = 300

	t.Run("kana", func(t *testing.T) {
		q := NewQuiz(domain.All)
		for _, mode := range []domain.Mode{domain.ModeHiragana, domain.ModeKatakana} {
			for _, direction := range []domain.Direction{domain.DirectionForward, domain.DirectionReverse, domain.DirectionListening} {
				for range draws / 6 {
					want := q.Generate(mode, direction, domain.SetAll)
					got, ok := q.Answer(want.Hiragana, mode, direction)
					if !ok || got.Answer != want.Answer || got.Prompt != want.Prompt || got.Glyph != want.Glyph || got.Romaji != want.Romaji {
						t.Fatalf("Answer(%q, %s, %s) = %+v, %v, want answer %q prompt %q", want.Hiragana, mode, direction, got, ok, want.Answer, want.Prompt)
					}
				}
			}
		}
	})

	t.Run("vocab", func(t *testing.T) {
		q := NewWordQuiz(testutil.Words())
		for _, direction := range []domain.WordDirection{domain.WordKanjiReading, domain.WordReadingMeaning, domain.WordMeaningReading, domain.WordListening} {
			for range draws / 4 {
				want := q.Generate(direction, domain.SetAllWords)
				got, ok := q.Answer(want.Word.ItemKey(), direction, want.StemOnly)
				if !ok || got.Answer != want.Answer || got.StemOnly != want.StemOnly || !slices.Equal(got.Accepted, want.Accepted) {
					t.Fatalf("Answer(%q, %s, %v) = %+v, %v, want answer %q accepted %v", want.Word.ItemKey(), direction, want.StemOnly, got, ok, want.Answer, want.Accepted)
				}
			}
		}
	})

	t.Run("verb", func(t *testing.T) {
		q := NewVerbQuiz(testutil.Words())
		for _, form := range domain.VerbForms {
			for range draws / len(domain.VerbForms) {
				want := q.Generate(form, domain.SetAllWords)
				got, ok := q.Answer(want.Word.ItemKey(), form)
				if !ok || got.Answer != want.Answer || got.Prompt != want.Prompt {
					t.Fatalf("Answer(%q, %s) = %+v, %v, want %q", want.Word.ItemKey(), form, got, ok, want.Answer)
				}
			}
		}
	})

	t.Run("particle", func(t *testing.T) {
		particles := testutil.Particles()
		q := NewParticleQuiz(particles, testutil.Words())
		for i := range particles {
			want := q.Generate(domain.SetAllWords, func([]domain.ParticleSentence) (int, error) { return i, nil })
			got, ok := q.Answer(want.Sentence.Key, want.Sentence.Prefix)
			if !ok || got.Sentence != want.Sentence {
				t.Fatalf("Answer(%q, %q) = %+v, %v, want %+v", want.Sentence.Key, want.Sentence.Prefix, got.Sentence, ok, want.Sentence)
			}
		}
	})

	t.Run("cloze", func(t *testing.T) {
		cloze := testutil.Cloze()
		q := NewClozeQuiz(cloze, testutil.Words())
		for i := range cloze {
			want := q.Generate(domain.SetAllWords, func([]domain.ClozeSentence) (int, error) { return i, nil })
			got, ok := q.Answer(want.Sentence.Key, want.Sentence.Prefix)
			if !ok || got.Sentence != want.Sentence || !slices.Equal(got.Accepted, want.Accepted) {
				t.Fatalf("Answer(%q, %q) = %+v, %v, want %+v", want.Sentence.Key, want.Sentence.Prefix, got, ok, want)
			}
		}
	})
}

func TestAnswerUnknownItem(t *testing.T) {
	if _, ok := NewQuiz(domain.All).Answer("nope", domain.ModeHiragana, domain.DirectionForward); ok {
		t.Error("kana: want ok=false")
	}
	if _, ok := NewWordQuiz(testutil.Words()).Answer("nope", domain.WordKanjiReading, false); ok {
		t.Error("vocab: want ok=false")
	}
	if _, ok := NewVerbQuiz(testutil.Words()).Answer("nope", domain.FormMasu); ok {
		t.Error("verb: want ok=false")
	}
	if _, ok := NewParticleQuiz(testutil.Particles(), testutil.Words()).Answer(testutil.Particles()[0].Key, "forged prefix"); ok {
		t.Error("particle: want ok=false for a prefix the sentence does not have")
	}
	if _, ok := NewClozeQuiz(testutil.Cloze(), testutil.Words()).Answer("nope", ""); ok {
		t.Error("cloze: want ok=false")
	}
}
