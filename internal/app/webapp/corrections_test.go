package webapp

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func saveCorrection(t *testing.T, h *Handler, said, ja, zh string) int64 {
	t.Helper()
	got := decodeEnvelope[correctionView](t, serve(t, h.handleCorrectionSave, "/ui/api/corrections", url.Values{"said": {said}, "ja": {ja}, "zh": {zh}, "note": {"note"}}))
	if got.View != "correction" || got.Data.ID == 0 {
		t.Fatalf("save = %+v, want a correction id", got)
	}
	return got.Data.ID
}

// A saved correction comes back in the sentence drill, with the learner's own
// line among the options, until it is deleted.
func TestCorrectionDrillsAsASentence(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	id := saveCorrection(t, h, "コーヒーがください。", "コーヒーをください。", "請給我咖啡。")
	saveCorrection(t, h, "水がのみます。", "水をのみます。", "我喝水。")
	saveCorrection(t, h, "駅はどこにですか。", "駅はどこですか。", "車站在哪裡？")

	seedDueProgress(t, store, domain.ItemSentence, domain.SentenceCompose, "コーヒーをください。")
	due := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if due.View != "sentence_quiz" || due.Data.Answer != "コーヒーをください。" || !slices.Contains(due.Data.Options, "コーヒーがください。") {
		t.Fatalf("due = %+v, want the correction with the learner's own line as an option", due)
	}

	answer := url.Values{"kind": {"sentence"}, "key": {"コーヒーをください。"}, "picked": {"コーヒーをください。"}}
	if got := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer)).Data; !got.Correct || got.Prompt != "請給我咖啡。" {
		t.Errorf("answer = %+v, want a correct answer to the correction", got)
	}

	serve(t, h.handleCorrectionDelete, "/ui/api/corrections/delete", url.Values{"id": {strconv.FormatInt(id, 10)}})
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", answer); rec.Code != http.StatusBadRequest {
		t.Errorf("answer after delete: status %d, want 400 for a sentence the learner no longer has", rec.Code)
	}
}

func TestCorrectionSaveRejects(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	tests := []struct {
		name string
		form url.Values
	}{
		{"no meaning", url.Values{"said": {"a"}, "ja": {"コーヒーをください。"}}},
		{"nothing changed", url.Values{"said": {"はい"}, "ja": {"はい。"}, "zh": {"是。"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := serveStatus(h.handleCorrectionSave, "/ui/api/corrections", tt.form); rec.Code != http.StatusBadRequest {
				t.Errorf("status %d, want 400", rec.Code)
			}
		})
	}
	if rec := serveStatus(h.handleCorrectionDelete, "/ui/api/corrections/delete", url.Values{"id": {"99"}}); rec.Code != http.StatusNotFound {
		t.Errorf("delete unknown: status %d, want 404", rec.Code)
	}
}
