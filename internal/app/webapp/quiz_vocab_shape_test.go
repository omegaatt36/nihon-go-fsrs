package webapp

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestVocabByShapeAsksEachWordItsOwnWay(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	seen := map[domain.WordDirection]bool{}
	for range 40 {
		q := decodeEnvelope[vocabQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=vocab&direction=by_shape&set=n5&input=type", nil)).Data
		seen[q.Direction] = true
		switch q.Direction {
		case domain.WordKanjiReading:
			if !q.Word.HasKanji() {
				t.Fatalf("kana-only %q asked for its reading", q.Word.Kana)
			}
		case domain.WordReadingMeaning:
			// A false friend is asked its meaning as well as its reading.
			if q.Word.HasKanji() && !q.Word.IsFalseFriend() {
				t.Fatalf("%q asked for its meaning, want its reading", q.Word.Kanji)
			}
		default:
			t.Fatalf("direction = %s", q.Direction)
		}
		if !strings.Contains(q.NextHref, "direction=by_shape") || !strings.Contains(q.NextHref, "input=type") {
			t.Fatalf("NextHref = %q, want the mode and typed input kept", q.NextHref)
		}
	}
	if !seen[domain.WordKanjiReading] {
		t.Errorf("directions = %v, want kanji words asked for their reading", seen)
	}
}
