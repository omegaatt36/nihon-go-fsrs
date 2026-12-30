package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

type fakeLearnerPreferencesStore struct {
	rows map[int64]learner.Preferences
}

func (s *fakeLearnerPreferencesStore) LearnerPreferences(_ context.Context, userID int64) (learner.Preferences, bool, error) {
	row, ok := s.rows[userID]
	return row, ok, nil
}

func (s *fakeLearnerPreferencesStore) SaveLearnerPreferences(_ context.Context, userID int64, preferences learner.Preferences) error {
	s.rows[userID] = preferences
	return nil
}

func newPreferencesTestHandler(t *testing.T) (*Handler, *fakeLearnerPreferencesStore) {
	t.Helper()
	h := newTestHandler(t)
	store := &fakeLearnerPreferencesStore{rows: map[int64]learner.Preferences{}}
	h.preferences = store
	return h, store
}

func TestLearnerPreferencesRoundTripThroughBootstrap(t *testing.T) {
	h, store := newPreferencesTestHandler(t)
	settings := `{"kana":{"input":"type","direction":"listening"},"cloze":{"input":"type"}}`
	prefs := `{"sessionLength":20}`

	req := authenticatedTestRequest(http.MethodPost, "/ui/api/preferences", strings.NewReader(`{"settings":`+settings+`,"prefs":`+prefs+`}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handleLearnerPreferencesSave(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("save preferences status = %d, body: %s", rec.Code, rec.Body.String())
	}
	if got := string(store.rows[0].Settings); got != settings {
		t.Errorf("stored settings = %s, want %s", got, settings)
	}

	rec = httptest.NewRecorder()
	h.handleBootstrap(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/bootstrap", nil))
	var envelope struct {
		Data struct {
			Preferences *learnerPreferencesView
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode bootstrap: %v, body: %s", err, rec.Body.String())
	}
	if envelope.Data.Preferences == nil {
		t.Fatal("bootstrap did not carry the stored preferences")
	}
	if got := string(envelope.Data.Preferences.Settings); got != settings {
		t.Errorf("bootstrap settings = %s, want %s", got, settings)
	}
}

func TestLearnerPreferencesRejectBadBlob(t *testing.T) {
	h, _ := newPreferencesTestHandler(t)
	req := authenticatedTestRequest(http.MethodPost, "/ui/api/preferences", strings.NewReader(`{"settings":[],"prefs":{}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handleLearnerPreferencesSave(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad preferences status = %d, want 400", rec.Code)
	}
}

func TestLearnerPreferencesRejectQueueFromAnotherAccount(t *testing.T) {
	h, store := newPreferencesTestHandler(t)
	for _, tc := range []struct {
		account string
		want    int
	}{{"42", http.StatusConflict}, {"0", http.StatusNoContent}} {
		req := authenticatedTestRequest(http.MethodPost, "/ui/api/preferences", strings.NewReader(`{"settings":{},"prefs":{}}`))
		req.Header.Set("X-Nihongo-Account", tc.account)
		rec := httptest.NewRecorder()
		h.handleLearnerPreferencesSave(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("account %s: status = %d, want %d", tc.account, rec.Code, tc.want)
		}
		if tc.want == http.StatusConflict && len(store.rows) != 0 {
			t.Fatal("mismatched account wrote preferences")
		}
	}
}

func TestDueQueueHonorsTypedPreferences(t *testing.T) {
	cases := []struct {
		name      string
		kind      study.ItemKind
		direction string
		itemKey   string
		settings  string
		wantView  string
	}{
		{
			name: "kana", kind: domain.ItemKana, direction: string(domain.DirectionForward), itemKey: "あ",
			settings: `{"kana":{"input":"type"}}`, wantView: "type_kana",
		},
		{
			name: "vocab", kind: domain.ItemVocab, direction: string(domain.WordKanjiReading), itemKey: testutil.Words()[0].ItemKey(),
			settings: `{"vocab":{"input":"type"}}`, wantView: "type_vocab",
		},
		{
			name: "cloze", kind: domain.ItemCloze, direction: domain.ClozeFill, itemKey: testutil.Cloze()[0].ItemKey(),
			settings: `{"cloze":{"input":"type"}}`, wantView: "cloze_quiz",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			h.preferences = &fakeLearnerPreferencesStore{rows: map[int64]learner.Preferences{
				0: {Settings: json.RawMessage(tc.settings), Prefs: json.RawMessage(`{}`)},
			}}
			seedProgressDue(t, store, tc.kind, tc.direction, tc.itemKey, time.Now().Add(-time.Hour))

			rec := httptest.NewRecorder()
			h.handleQuiz(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/quiz?kind=due", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("due quiz status = %d, body: %s", rec.Code, rec.Body.String())
			}
			var envelope struct {
				View string
				Data struct {
					Input string
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode due quiz: %v, body: %s", err, rec.Body.String())
			}
			if envelope.View != tc.wantView {
				t.Errorf("view = %q, want %q", envelope.View, tc.wantView)
			}
			if tc.kind == domain.ItemCloze && envelope.Data.Input != string(webpart.InputType) {
				t.Errorf("cloze input = %q, want type", envelope.Data.Input)
			}
		})
	}
}
