package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reminder"
)

type statusSourceStub struct {
	users []reminder.UserStatus
	err   error
	last  reminder.CycleResult
	has   bool
}

func (s *statusSourceStub) UserStatuses(context.Context) ([]reminder.UserStatus, error) {
	return s.users, s.err
}

func (s *statusSourceStub) LastCycle() (reminder.CycleResult, bool) { return s.last, s.has }

type triggerStub struct {
	result    reminder.CycleResult
	err       error
	calls     int
	sendOut   reminder.SendOutcome
	sendErr   error
	sendCalls []int64
}

func (s *triggerStub) RunOnce(context.Context) (reminder.CycleResult, error) {
	s.calls++
	return s.result, s.err
}

func (s *triggerStub) SendUser(_ context.Context, userID int64) (reminder.SendOutcome, error) {
	s.sendCalls = append(s.sendCalls, userID)
	return s.sendOut, s.sendErr
}

func newAdminReminderHandler(t *testing.T, adminID int64, devMode bool, src AdminReminderStatusSource, trig AdminReminderTrigger) *Handler {
	t.Helper()
	h, err := newHandler(Params{
		Quizzes:              practice.Quizzes{Kana: practice.NewQuiz(domain.All)},
		Allowlist:            NewAllowlist(""),
		AdminUserID:          adminID,
		DevMode:              devMode,
		Sessions:             NewSessionStore(newMemorySessionRepo()),
		AdminReminderStatus:  src,
		AdminReminderTrigger: trig,
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	putSession(t, h.sessions, "test-session", adminID)
	t.Cleanup(func() { h.sessions.Close() })
	return h
}

func captureLogsWebapp(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func TestAdminPageShowsDueCountsDedupAndLastCycle(t *testing.T) {
	src := &statusSourceStub{
		users: []reminder.UserStatus{
			{UserID: 1, DueCounts: map[study.ItemKind]int{domain.ItemKana: 2}, TotalDue: 2},
			{UserID: 2, DueCounts: map[study.ItemKind]int{}, TotalDue: 0, RemindedToday: true},
		},
		last: reminder.CycleResult{At: time.Date(2026, 8, 27, 9, 0, 0, 0, time.Local), Scanned: 2, Sent: 1}, has: true,
	}
	h := newAdminReminderHandler(t, 777, true, src, &triggerStub{})
	rec := httptest.NewRecorder()
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	mux.ServeHTTP(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/admin", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin status = %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		View string
		Data adminView
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.View != "admin" || !response.Data.RemindersConfigured || len(response.Data.Users) != 2 {
		t.Fatalf("admin response = %+v", response)
	}
	first, second := response.Data.Users[0], response.Data.Users[1]
	if first.UserID != 1 || first.TotalDue != 2 || first.DueCounts[domain.ItemKana] != 2 || first.RemindedToday {
		t.Errorf("first user = %+v", first)
	}
	if second.UserID != 2 || second.TotalDue != 0 || !second.RemindedToday {
		t.Errorf("second user = %+v", second)
	}
	if !response.Data.HasLast || response.Data.Last.Scanned != 2 || response.Data.Last.Sent != 1 || !response.Data.Last.At.Equal(src.last.At) {
		t.Errorf("last cycle = %+v", response.Data)
	}
}

func TestAdminTriggerEndpointRunsAndLogsStructuredRecord(t *testing.T) {
	buf := captureLogsWebapp(t)
	src := &statusSourceStub{users: []reminder.UserStatus{{UserID: 1, TotalDue: 1}}}
	trig := &triggerStub{result: reminder.CycleResult{
		At:           time.Date(2026, 8, 27, 10, 0, 0, 0, time.Local),
		Scanned:      3,
		Sent:         1,
		SkippedDedup: 1,
	}}
	h := newAdminReminderHandler(t, 777, true, src, trig)

	rec := httptest.NewRecorder()
	h.handleAdminTrigger(rec, authenticatedTestRequest(http.MethodPost, "/ui/admin/remind", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /ui/admin/remind status = %d, want 200", rec.Code)
	}
	if trig.calls != 1 {
		t.Fatalf("trigger calls = %d, want 1", trig.calls)
	}
	if got := decodeEnvelope[adminView](t, rec).Data; got.Triggered == nil || got.Triggered.Sent != 1 || got.TriggerError != "" {
		t.Errorf("admin view = %+v, want the triggered cycle's result", got)
	}

	var record map[string]any
	found := false
	for line := range bytes.SplitSeq(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var m map[string]any
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		if m["msg"] == "admin triggered immediate reminder cycle" {
			record, found = m, true
			break
		}
	}
	if !found {
		t.Fatalf("no structured trigger record in logs:\n%s", buf.String())
	}
	for k, want := range map[string]any{"admin_id": float64(777), "scanned": float64(3), "sent": float64(1), "skipped_dedup": float64(1)} {
		if got := record[k]; got != want {
			t.Errorf("trigger log %s = %v, want %v", k, got, want)
		}
	}
	if _, ok := record["triggered_at"]; !ok {
		t.Error("trigger log missing triggered_at timestamp")
	}
}

func TestAdminRoutesAbsentWhenFeatureDisabled(t *testing.T) {
	h := newAdminReminderHandler(t, 0, false, &statusSourceStub{}, &triggerStub{})

	mux := http.NewServeMux()
	h.registerRoutes(mux)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/ui/admin"},
		{http.MethodPost, "/ui/admin/remind"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, authenticatedTestRequest(tc.method, tc.path, nil))
		if rec.Code == http.StatusOK {
			t.Errorf("%s %s served despite admin being disabled", tc.method, tc.path)
		}
	}
}

func TestAdminRoutesAbsentWhenDevModeWithoutAdminID(t *testing.T) {
	h := newAdminReminderHandler(t, 0, true, &statusSourceStub{}, &triggerStub{})

	mux := http.NewServeMux()
	h.registerRoutes(mux)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/ui/admin"},
		{http.MethodPost, "/ui/admin/remind"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, authenticatedTestRequest(tc.method, tc.path, nil))
		if rec.Code == http.StatusOK {
			t.Errorf("%s %s served despite admin ID being unset in dev mode", tc.method, tc.path)
		}
	}
}

func TestAdminTriggerFailsOpenWithMessageOnError(t *testing.T) {
	trig := &triggerStub{err: errors.New("cycle aborted")}
	h := newAdminReminderHandler(t, 777, true, &statusSourceStub{}, trig)

	rec := httptest.NewRecorder()
	h.handleAdminTrigger(rec, authenticatedTestRequest(http.MethodPost, "/ui/admin/remind", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if got := decodeEnvelope[adminView](t, rec).Data; got.TriggerError == "" || got.Triggered != nil {
		t.Errorf("admin view = %+v, want the failure message and no result", got)
	}
}

// A user_id query param scopes the trigger to one learner: the cycle path
// must stay untouched and the outcome box explains a skip.
func TestAdminTriggerSingleUserSend(t *testing.T) {
	trig := &triggerStub{sendOut: reminder.SendOutcome{UserID: 7, Reason: reminder.SendReasonAlreadySent}}
	src := &statusSourceStub{users: []reminder.UserStatus{{UserID: 7, TotalDue: 3}}}
	h := newAdminReminderHandler(t, 777, true, src, trig)

	rec := httptest.NewRecorder()
	req := authenticatedTestRequest(http.MethodPost, "/ui/admin/remind?user_id=7", nil)
	h.handleAdminTrigger(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if len(trig.sendCalls) != 1 || trig.sendCalls[0] != 7 {
		t.Fatalf("send calls = %v, want [7]", trig.sendCalls)
	}
	if trig.calls != 0 {
		t.Errorf("RunOnce calls = %d, want 0 (user_id must not fan out to everyone)", trig.calls)
	}
	if got := decodeEnvelope[adminView](t, rec).Data.SendResult; got == nil || got.UserID != 7 || got.Reason != reminder.SendReasonAlreadySent {
		t.Errorf("send result = %+v, want user 7 skipped as already sent", got)
	}
}

func TestAdminTriggerSingleUserRejectsBadUserID(t *testing.T) {
	trig := &triggerStub{}
	h := newAdminReminderHandler(t, 777, true, &statusSourceStub{}, trig)

	rec := httptest.NewRecorder()
	h.handleAdminTrigger(rec, authenticatedTestRequest(http.MethodPost, "/ui/admin/remind?user_id=abc", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	rec2 := httptest.NewRecorder()
	h.handleAdminTrigger(rec2, authenticatedTestRequest(http.MethodPost, "/ui/admin/remind?user_id=-5", nil))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec2.Code)
	}
	if len(trig.sendCalls) != 0 {
		t.Errorf("send calls = %v, want none", trig.sendCalls)
	}
}
