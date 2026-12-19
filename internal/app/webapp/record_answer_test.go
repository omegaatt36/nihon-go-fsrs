package webapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type failingAnswerRepository struct{ study.ProgressRepository }

func (failingAnswerRepository) Get(context.Context, int64, study.ItemKind, string, string) (study.Progress, bool, error) {
	return study.Progress{}, false, errors.New("storage unavailable")
}

func TestAnswerPersistenceFailureDoesNotReturnResult(t *testing.T) {
	for _, kind := range []string{"kana", "vocab", "verb", "particle", "cloze"} {
		t.Run(kind, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			q := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind="+kind, nil))
			form := answerForm(q.View, q.Data, q.Data.Answer)
			h.scheduler = practice.NewScheduler(failingAnswerRepository{store})
			rec := serveStatus(h.handleAnswer, "/ui/answer", form)
			if rec.Code != http.StatusServiceUnavailable || decodeEnvelopeError(t, rec) != "failed to save answer" {
				t.Fatalf("save failure = %d %s", rec.Code, rec.Body.String())
			}
			h.scheduler = practice.NewScheduler(store)
			serve(t, h.handleAnswer, "/ui/answer", form)
		})
	}
}

func TestAnswerRetryDoesNotDuplicateSavedMiss(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	form := url.Values{"kind": {"kana"}, "key": {"あ"}, "direction": {"forward"}, "picked": {"wrong"}, "request_id": {"stable-attempt"}}
	serve(t, h.handleAnswer, "/ui/answer", form)
	serve(t, h.handleAnswer, "/ui/answer", form)
	p, ok, err := store.Get(t.Context(), 0, domain.ItemKana, "forward", "あ")
	if err != nil || !ok || p.Wrong != 1 {
		t.Fatalf("replay changed progress: %+v, %v", p, err)
	}
	form.Set("picked", "different wrong answer")
	if rec := serveStatus(h.handleAnswer, "/ui/answer", form); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("different answer accepted with saved ID: %d", rec.Code)
	}
}

func TestEarlyPracticeRecordsHistoryWithoutChangingSchedule(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	form := url.Values{"kind": {"kana"}, "key": {"あ"}, "direction": {"forward"}, "picked": {"あ"}, "request_id": {"initial"}}
	serve(t, h.handleAnswer, "/ui/answer", form)
	before, _, err := store.Get(t.Context(), 0, domain.ItemKana, "forward", "あ")
	if err != nil {
		t.Fatal(err)
	}
	form.Set("request_id", "extra")
	serve(t, h.handleAnswer, "/ui/answer", form)
	serve(t, h.handleAnswer, "/ui/answer", form)
	after, _, err := store.Get(t.Context(), 0, domain.ItemKana, "forward", "あ")
	if err != nil || before != after {
		t.Fatalf("extra practice changed schedule: before %+v after %+v err %v", before, after, err)
	}
	history, err := store.AnswersSince(t.Context(), 0, time.Now().Add(-time.Minute))
	if err != nil || len(history) != 2 {
		t.Fatalf("extra practice history = %+v, %v", history, err)
	}
	recall, err := store.RecallReport(t.Context(), 0, time.Now())
	if err != nil || recall.NextDay.Total != 0 || recall.ThreeDays.Total != 0 {
		t.Fatalf("extra practice counted as delayed recall: %+v, %v", recall, err)
	}
}

// A known item records its answer, except for an in-round retry; a forged key
// is rejected before anything reaches the progress table.
func TestAnswerRecordsOnlyKnownItems(t *testing.T) {
	word := findWord(t, domain.LevelN5)
	tests := []struct {
		name       string
		form       url.Values
		kind       study.ItemKind
		key        string
		wantStatus int
		wantStored bool
	}{
		{"vocab from the pool", url.Values{"kind": {"vocab"}, "key": {word.ItemKey()}, "picked": {word.Kana}, "direction": {"kanji_to_reading"}}, domain.ItemVocab, word.ItemKey(), http.StatusOK, true},
		{"vocab in-round retry", url.Values{"kind": {"vocab"}, "key": {word.ItemKey()}, "picked": {word.Kana}, "direction": {"kanji_to_reading"}, "retry": {"1"}}, domain.ItemVocab, word.ItemKey(), http.StatusOK, false},
		{"vocab forged key", url.Values{"kind": {"vocab"}, "key": {strings.Repeat("x", 4096) + "\ty"}, "picked": {"y"}, "direction": {"kanji_to_reading"}}, domain.ItemVocab, strings.Repeat("x", 4096) + "\ty", http.StatusBadRequest, false},
		{"kana forged key", url.Values{"kind": {"kana"}, "key": {strings.Repeat("z", 4096)}, "picked": {"a"}}, domain.ItemKana, strings.Repeat("z", 4096), http.StatusBadRequest, false},
		{"cloze forged key", url.Values{"kind": {"cloze"}, "key": {"nope"}, "picked": {"a"}}, domain.ItemCloze, "nope", http.StatusBadRequest, false},
		{"particle forged key", url.Values{"kind": {"particle"}, "key": {"nope"}, "picked": {"は"}}, domain.ItemParticle, "nope", http.StatusBadRequest, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			if rec := serveStatus(h.handleAnswer, "/ui/answer", tt.form); rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			rows, err := h.scheduler.ItemProgress(t.Context(), 0, tt.kind, tt.key)
			if err != nil {
				t.Fatalf("ItemProgress: %v", err)
			}
			if stored := len(rows) > 0; stored != tt.wantStored {
				t.Errorf("progress stored = %v, want %v", stored, tt.wantStored)
			}
		})
	}
}
