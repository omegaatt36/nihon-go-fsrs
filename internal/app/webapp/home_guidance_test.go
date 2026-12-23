package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestHomeLearningGuidance(t *testing.T) {
	for _, tc := range []struct {
		name      string
		answered  bool
		yesterday bool
		due       bool
		want      string
		wantToday int
	}{
		{name: "first visit", want: "new"},
		{name: "answered today", answered: true, want: "completed", wantToday: 1},
		{name: "returning learner", answered: true, yesterday: true, want: "idle"},
		{name: "due takes priority", answered: true, due: true, want: "due", wantToday: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			now := time.Now()
			if tc.answered {
				at := now
				if tc.yesterday {
					at = now.AddDate(0, 0, -1)
				}
				p := study.Progress{UserID: 0, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: string(domain.DirectionForward), Correct: 1, LastSeen: at, DueAt: now.Add(24 * time.Hour)}
				if tc.due {
					p.DueAt = now.Add(-time.Hour)
				}
				if err := store.RecordAnswerOnce(context.Background(), study.Progress{}, p, true, study.InputChoice, true, "", ""); err != nil {
					t.Fatal(err)
				}
			}
			rec := httptest.NewRecorder()
			h.handleHome(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/home", nil))
			var got struct{ Data homeView }
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || got.Data.LearningState != tc.want || got.Data.TodayAnswers != tc.wantToday {
				t.Fatalf("home = %d %s, want state %s / %d answers", rec.Code, rec.Body.String(), tc.want, tc.wantToday)
			}
		})
	}
}

func TestHomeWithoutProgressSourceDoesNotClaimCompletion(t *testing.T) {
	h := newTestHandler(t)
	rec := httptest.NewRecorder()
	h.handleHome(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/home", nil))
	var got struct{ Data homeView }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Data.LearningState != "unavailable" {
		t.Fatalf("state = %s", got.Data.LearningState)
	}
}

func TestBootstrapAccountIdentity(t *testing.T) {
	h := newTestHandler(t)
	putSession(t, h.sessions, "large-user", 9007199254740993)
	for _, tc := range []struct{ cookie, want string }{{"large-user", "9007199254740993"}, {"", ""}} {
		req := httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil)
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: tc.cookie})
		}
		rec := httptest.NewRecorder()
		h.handleBootstrap(rec, req)
		var got struct{ Data struct{ UserID string } }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Data.UserID != tc.want {
			t.Fatalf("identity = %q, want %q", got.Data.UserID, tc.want)
		}
	}
}
