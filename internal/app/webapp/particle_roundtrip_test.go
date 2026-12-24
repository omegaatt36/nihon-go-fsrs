package webapp

import (
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestParticleQuizRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[japanese.ParticleQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=particle&set=all", nil))
	if q.View != "particle_quiz" || !strings.Contains(q.Data.Prompt, "◯") {
		t.Fatalf("question = %q %q, want a particle_quiz with a blank", q.View, q.Data.Prompt)
	}

	post := func(picked string) japanese.ParticleAnswerView {
		form := url.Values{"kind": {"particle"}, "set": {"all"}, "key": {q.Data.Sentence.Key}, "prefix": {q.Data.Sentence.Prefix}, "picked": {picked}}
		return decodeEnvelope[japanese.ParticleAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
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

func TestParticleAnswerAudioAndSpeech(t *testing.T) {
	ps := testutil.Particles()
	if len(ps) < 2 {
		t.Fatalf("need at least 2 particle fixtures")
	}
	withClip, withoutClip := ps[0], ps[1]

	h := newTestHandler(t)
	attachTestAudioManifest(h, map[string]domain.AudioManifestItem{
		domain.AudioExampleID(withClip.Full()): {
			Kind: "example", Text: withClip.Full(),
			File: "examples/particle.mp3", Rev: "p001",
			TextSHA256: domain.SHA256Hex(withClip.Full()),
		},
	})

	tests := []struct {
		name      string
		sentence  domain.ParticleSentence
		wantAudio string
	}{
		{name: "particle sentence with manifest clip", sentence: withClip, wantAudio: "examples/particle.mp3?v=p001"},
		{name: "particle sentence without manifest clip", sentence: withoutClip, wantAudio: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"kind": {"particle"}, "set": {"all"}, "key": {tc.sentence.Key}, "prefix": {tc.sentence.Prefix}, "picked": {tc.sentence.Answer}}
			res := decodeEnvelope[japanese.ParticleAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
			if res.Audio != tc.wantAudio || res.Speech != tc.sentence.Full() {
				t.Errorf("got (Audio=%q, Speech=%q), want (%q, %q)", res.Audio, res.Speech, tc.wantAudio, tc.sentence.Full())
			}
		})
	}
}
