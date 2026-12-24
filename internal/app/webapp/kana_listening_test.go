package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestKanaListeningQuestionCarriesAudioPrompt(t *testing.T) {
	h := newTestHandler(t)
	rec := httptest.NewRecorder()
	h.handleQuiz(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/quiz?mode=hiragana&direction=listening&set=seion", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("listening quiz status = %d, body: %s", rec.Code, rec.Body.String())
	}

	var envelope struct {
		View string
		Data japanese.KanaQuizView
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode listening quiz: %v, body: %s", err, rec.Body.String())
	}
	if envelope.View != "quiz" {
		t.Errorf("view = %q, want quiz", envelope.View)
	}
	if envelope.Data.Direction != domain.DirectionListening {
		t.Errorf("Direction = %q, want listening", envelope.Data.Direction)
	}
	if !envelope.Data.PromptAudio || envelope.Data.Audio == "" {
		t.Errorf("PromptAudio/Audio = %v/%q, want true and a clip", envelope.Data.PromptAudio, envelope.Data.Audio)
	}
	if envelope.Data.Prompt != "" {
		t.Errorf("Prompt = %q, want empty", envelope.Data.Prompt)
	}

	rec = httptest.NewRecorder()
	h.handleQuiz(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/quiz?mode=hiragana&direction=listening&set=seion&input=type", nil))
	var typed struct{ View string }
	if err := json.Unmarshal(rec.Body.Bytes(), &typed); err != nil {
		t.Fatalf("decode typed listening quiz: %v", err)
	}
	if typed.View != "type_kana" {
		t.Errorf("typed listening view = %q, want type_kana", typed.View)
	}
}
