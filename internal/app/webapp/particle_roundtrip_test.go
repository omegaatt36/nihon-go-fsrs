package webapp

import (
	"net/url"
	"strings"
	"testing"
)

func TestParticleQuizRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[particleQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=particle&set=all", nil))
	if q.View != "particle_quiz" || !strings.Contains(q.Data.Prompt, "◯") {
		t.Fatalf("question = %q %q, want a particle_quiz with a blank", q.View, q.Data.Prompt)
	}

	post := func(picked string) particleAnswerView {
		form := url.Values{"kind": {"particle"}, "set": {"all"}, "key": {q.Data.Sentence.Key}, "prefix": {q.Data.Sentence.Prefix}, "picked": {picked}}
		return decodeEnvelope[particleAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	}
	if got := post(q.Data.Answer); !got.Correct || got.Sentence != q.Data.Sentence {
		t.Errorf("correct pick: %+v, want the asked sentence scored correct", got)
	}
	for _, wrong := range q.Data.Options {
		if wrong != q.Data.Answer {
			if got := post(wrong); got.Correct {
				t.Errorf("wrong pick %q scored correct", wrong)
			}
			break
		}
	}
}
