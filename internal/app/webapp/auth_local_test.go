package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatalf("no %q cookie in %v", sessionCookieName, rec.Result().Header.Values("Set-Cookie"))
	return nil
}

func TestHandleAuthLocal(t *testing.T) {
	tests := []struct {
		name        string
		localUserID int64
		wantStatus  int
	}{
		{"enabled signs into the local account", 7, http.StatusOK},
		{"disabled falls through to the Telegram arm", 0, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			h.localUserID = tt.localUserID
			rec := httptest.NewRecorder()
			h.handleAuth(rec, httptest.NewRequest(http.MethodPost, "/ui/api/auth?local=true", nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body: %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			var resp AuthResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.Authorized {
				t.Fatalf("response = %+v, err = %v", resp, err)
			}
			uid, ok := h.sessions.Get(t.Context(), sessionCookie(t, rec).Value)
			if !ok || uid != tt.localUserID {
				t.Errorf("session user = %d (found %v), want %d", uid, ok, tt.localUserID)
			}
		})
	}
}

func TestNewHandlerRejectsUnusableLocalUser(t *testing.T) {
	tests := []struct {
		name      string
		allowlist string
		localID   int64
		wantErr   bool
	}{
		{"off", "111", 0, false},
		{"allowed", "111", 111, false},
		{"unrestricted", "", 5, false},
		{"not on the allowlist", "111", 5, true},
		{"negative", "", -1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := newJapaneseHandler(practice.Quizzes{}, Params{Allowlist: NewAllowlist(tt.allowlist), LocalUserID: tt.localID, Sessions: NewSessionStore(newMemorySessionRepo())})
			if h != nil {
				t.Cleanup(h.sessions.Close)
			}
			if (err != nil) != tt.wantErr {
				t.Fatalf("newHandler error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCodesAreOfferedOnlyWhereSomeoneNeedsThem(t *testing.T) {
	tests := []struct {
		name   string
		params Params
		want   bool
	}{
		{"hosted", Params{Allowlist: NewAllowlist("7")}, true},
		{"open to guests", Params{Allowlist: NewAllowlist("")}, true},
		{"one local account", Params{Allowlist: NewAllowlist(""), LocalUserID: 7}, false},
		{"one local account on the allowlist", Params{Allowlist: NewAllowlist("7"), LocalUserID: 7}, false},
		{"local account beside another", Params{Allowlist: NewAllowlist("7,8"), LocalUserID: 7}, true},
		{"dev mode", Params{Allowlist: NewAllowlist(""), LocalUserID: 7, DevMode: true}, true},
		{"local account beside the bot", Params{Allowlist: NewAllowlist(""), LocalUserID: 7, BotSignIn: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.params.Sessions, tt.params.OTP = NewSessionStore(newMemorySessionRepo()), otp.New()
			t.Cleanup(tt.params.Sessions.Close)
			h, err := newJapaneseHandler(practice.Quizzes{}, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			h.handleBootstrap(rec, httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil))
			got := decodeEnvelope[struct{ CodeSignIn, LocalSignIn bool }](t, rec).Data
			if got.CodeSignIn != tt.want || got.LocalSignIn != (tt.params.LocalUserID > 0) {
				t.Errorf("bootstrap = %+v, want codes %v and one-tap sign-in %v", got, tt.want, tt.params.LocalUserID > 0)
			}
			if _, view := devicesRequest(t, h, startSession(t, h.sessions, 7), nil); view.CanAdd != tt.want {
				t.Errorf("a code for another device is offered = %v, want %v", view.CanAdd, tt.want)
			}
		})
	}
}

func TestSignInAdoptsDeviceTimezone(t *testing.T) {
	tests := []struct {
		name  string
		saved *study.DailyPlan
		zone  string
		want  study.DailyPlan
	}{
		{"new learner takes the device zone", nil, "America/Chicago", study.DailyPlan{NewLimit: 5, Timezone: "America/Chicago", Saved: true}},
		{"saved plan stays", &study.DailyPlan{NewLimit: 9, Timezone: "Asia/Tokyo"}, "America/Chicago", study.DailyPlan{NewLimit: 9, Timezone: "Asia/Tokyo", Saved: true}},
		{"unknown zone is ignored", nil, "Mars/Olympus", study.DailyPlan{NewLimit: 5, Timezone: domain.DefaultTimezone()}},
		{"no zone is ignored", nil, "", study.DailyPlan{NewLimit: 5, Timezone: domain.DefaultTimezone()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			h.localUserID = 7
			if tt.saved != nil {
				if err := h.scheduler.SaveDailyPlan(t.Context(), 7, *tt.saved); err != nil {
					t.Fatal(err)
				}
			}
			req := httptest.NewRequest(http.MethodPost, "/ui/api/auth?local=true", nil)
			req.Header.Set(timezoneHeader, tt.zone)
			rec := httptest.NewRecorder()
			h.handleAuth(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
			}
			plan, _, err := h.scheduler.DailyPlan(t.Context(), 7, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			plan.Introduced = 0
			if plan != tt.want {
				t.Errorf("plan = %+v, want %+v", plan, tt.want)
			}
		})
	}
}

func TestSessionsAreIndependentAcrossApps(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/ui/", nil)
	var apps []*Handler
	for i, name := range []string{"", "english_session"} {
		sessions := NewSessionStore(newMemorySessionRepo())
		t.Cleanup(sessions.Close)
		h, err := newJapaneseHandler(practice.Quizzes{}, Params{Allowlist: NewAllowlist(""), Sessions: sessions, SessionCookieName: name})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := h.sessionUserID(req); ok {
			t.Fatal("accepted another application's session")
		}
		rec := httptest.NewRecorder()
		if err := h.issueSessionCookie(rec, req, int64(i+1), "", deviceSession); err != nil {
			t.Fatal(err)
		}
		cookie := rec.Result().Cookies()[0]
		if name == "" {
			name = sessionCookieName
		}
		if cookie.Name != name {
			t.Fatalf("cookie name=%s, want %s", cookie.Name, name)
		}
		req.AddCookie(cookie)
		apps = append(apps, h)
	}
	for i, h := range apps {
		uid, ok := h.sessionUserID(req)
		if !ok || uid != int64(i+1) {
			t.Errorf("session %s resolved to %d, found %v", h.cookieName, uid, ok)
		}
	}
}
