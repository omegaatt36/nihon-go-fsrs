package webapp

import (
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestClozeQuizRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[clozeQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=cloze&set=all", nil))
	if q.View != "cloze_quiz" || !strings.Contains(q.Data.Prompt, "◯") {
		t.Fatalf("question = %q %q, want a cloze_quiz with a blank", q.View, q.Data.Prompt)
	}

	form := url.Values{"kind": {"cloze"}, "set": {"all"}, "key": {q.Data.Sentence.Key}, "prefix": {q.Data.Sentence.Prefix}, "picked": {q.Data.Answer}}
	got := decodeEnvelope[clozeAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form))
	if got.View != "cloze_result" || !got.Data.Correct || got.Data.Sentence != q.Data.Sentence {
		t.Fatalf("result = %q %+v, want the asked sentence scored correct", got.View, got.Data)
	}
}

// A blank written as the kanji headword also accepts its reading when typed.
func TestClozeTypedAnswerAcceptsReading(t *testing.T) {
	cat := testutil.Catalog()
	var s domain.ClozeSentence
	var word domain.Word
	for _, c := range testutil.Cloze() {
		if w, ok := cat.FindWord(c.Key); ok && c.Answer == w.Kanji && w.Kana != w.Kanji {
			s, word = c, w
			break
		}
	}
	if s.Key == "" {
		t.Fatal("no cloze sentence blanks a kanji headword")
	}
	h := newTestHandler(t)
	form := url.Values{"kind": {"cloze"}, "set": {"all"}, "input": {"type"}, "key": {s.Key}, "prefix": {s.Prefix}, "picked": {word.Kana}}
	got := decodeEnvelope[clozeAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	if !got.Correct || !strings.Contains(got.NextHref, "input=type") {
		t.Fatalf("typed reading %q for %q: %+v, want correct and typed mode kept", word.Kana, s.Answer, got)
	}
}
