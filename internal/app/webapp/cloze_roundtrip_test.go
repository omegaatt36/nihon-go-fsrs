package webapp

import (
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestClozeQuizRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[japanese.ClozeQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=cloze&set=all", nil))
	if q.View != "cloze_quiz" || !strings.Contains(q.Data.Prompt, "◯") {
		t.Fatalf("question = %q %q, want a cloze_quiz with a blank", q.View, q.Data.Prompt)
	}

	form := url.Values{"kind": {"cloze"}, "set": {"all"}, "key": {q.Data.Sentence.Key}, "prefix": {q.Data.Sentence.Prefix}, "picked": {q.Data.Answer}}
	got := decodeEnvelope[japanese.ClozeAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form))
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
	got := decodeEnvelope[japanese.ClozeAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	if !got.Correct || !strings.Contains(got.NextHref, "input=type") {
		t.Fatalf("typed reading %q for %q: %+v, want correct and typed mode kept", word.Kana, s.Answer, got)
	}
}

func TestClozeAnswerAudioAndExplainStripsAudioFields(t *testing.T) {
	cs := testutil.Cloze()
	if len(cs) < 2 {
		t.Fatalf("need at least 2 cloze fixtures")
	}
	withClip, withoutClip := cs[0], cs[1]

	h := newTestHandler(t)
	attachTestAudioManifest(h, map[string]domain.AudioManifestItem{
		domain.AudioExampleID(withClip.Full()): {
			Kind: "example", Text: withClip.Full(),
			File: "examples/cloze.mp3", Rev: "z001",
			TextSHA256: domain.SHA256Hex(withClip.Full()),
		},
	})

	tests := []struct {
		name      string
		sentence  domain.ClozeSentence
		wantAudio string
	}{
		{name: "cloze sentence with manifest clip", sentence: withClip, wantAudio: "examples/cloze.mp3?v=z001"},
		{name: "cloze sentence without manifest clip", sentence: withoutClip, wantAudio: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"kind": {"cloze"}, "set": {"all"}, "key": {tc.sentence.Key}, "prefix": {tc.sentence.Prefix}, "picked": {tc.sentence.Answer}}
			res := decodeEnvelope[japanese.ClozeAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
			if res.Audio != tc.wantAudio || res.Speech != tc.sentence.Full() {
				t.Errorf("got (Audio=%q, Speech=%q), want (%q, %q)", res.Audio, res.Speech, tc.wantAudio, tc.sentence.Full())
			}
		})
	}

	t.Run("explainPrompt strips audio fields at top level and inside Word", func(t *testing.T) {
		raw := `{"NextHref":"/x","Picked":"a","Audio":"top.mp3","ExampleAudio":"ex.mp3","PitchDemoAudio":"pd.mp3","PitchDemoText":"花が","Word":{"Kanji":"花","Kana":"はな","Audio":"w.mp3","ExampleAudio":"we.mp3","PitchDemoAudio":"wd.mp3","PitchDemoText":"花が"}}`
		prompt, err := explainPrompt(explainTicket{View: "vocab_result", Result: []byte(raw)})
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"Audio", "ExampleAudio", "PitchDemoAudio", "PitchDemoText", "top.mp3", "w.mp3", "wd.mp3"} {
			if strings.Contains(prompt, forbidden) {
				t.Errorf("prompt leaked %q: %s", forbidden, prompt)
			}
		}
		if !strings.Contains(prompt, `"Kanji":"花"`) {
			t.Errorf("prompt dropped word payload: %s", prompt)
		}
	})
}
