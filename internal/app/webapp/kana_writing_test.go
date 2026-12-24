package webapp

import (
	"net/url"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestKanaWritingQuestionPromptsRomajiWithAudio(t *testing.T) {
	h := newTestHandler(t)
	// A writing question never renders the typed form, even when the drill's input is typed.
	for _, target := range []string{
		"/ui/quiz?mode=katakana&direction=writing&set=seion",
		"/ui/quiz?mode=katakana&direction=writing&set=seion&input=type",
	} {
		q := decodeEnvelope[japanese.KanaQuizView](t, serve(t, h.handleQuiz, target, nil))
		if q.View != "quiz" {
			t.Fatalf("%s: view = %q, want quiz", target, q.View)
		}
		if q.Data.Direction != domain.DirectionWriting || q.Data.Mode != domain.ModeKatakana {
			t.Fatalf("%s: question = %+v", target, q.Data)
		}
		if q.Data.Prompt != q.Data.Romaji || q.Data.Answer != q.Data.Glyph || len(q.Data.Options) != 0 {
			t.Errorf("%s: prompt/answer/options = %q/%q/%v, want romaji, glyph, none", target, q.Data.Prompt, q.Data.Answer, q.Data.Options)
		}
		if !q.Data.PromptAudio {
			t.Errorf("%s: PromptAudio = false, want the clip to repeat the romaji", target)
		}
		next, err := url.Parse(q.Data.NextHref)
		if err != nil || next.Query().Get("input") != "" || next.Query().Get("direction") != "writing" {
			t.Errorf("%s: NextHref = %q, want the writing drill without input=type", target, q.Data.NextHref)
		}
	}
}

func TestKanaWritingSelfGradeScores(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	// 寫對了 sends the glyph back; 寫錯了 and 我不知道 send nothing.
	for _, tc := range []struct {
		picked  string
		correct bool
	}{{"ア", true}, {"", false}} {
		form := url.Values{"kind": {"kana"}, "key": {"あ"}, "mode": {"katakana"}, "direction": {"writing"}, "picked": {tc.picked}}
		r := decodeEnvelope[japanese.KanaAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form))
		if r.Data.Correct != tc.correct {
			t.Errorf("picked %q: Correct = %v, want %v", tc.picked, r.Data.Correct, tc.correct)
		}
	}
	rows, err := store.ItemProgress(t.Context(), 0, domain.ItemKana, "あ")
	if err != nil || len(rows) != 1 || rows[0].Direction != "katakana:writing" {
		t.Fatalf("rows = %+v, %v; want one katakana:writing card", rows, err)
	}
}
