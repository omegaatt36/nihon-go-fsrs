package webapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// fakeSettingsStore behaves like the sqlite-backed adapter: an absent row
// reads as the defaults, Save replaces the row. Keyed per user so the page
// handlers can be asserted through the store itself.
type fakeSettingsStore struct {
	mu   sync.Mutex
	rows map[int64]domain.ReminderSettings
}

func newFakeSettingsStore() *fakeSettingsStore {
	return &fakeSettingsStore{rows: make(map[int64]domain.ReminderSettings)}
}

func (s *fakeSettingsStore) Get(_ context.Context, userID int64) (domain.ReminderSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if row, ok := s.rows[userID]; ok {
		return row, nil
	}
	return domain.DefaultReminderSettings(), nil
}

func (s *fakeSettingsStore) Save(_ context.Context, userID int64, settings domain.ReminderSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := settings.Validate(); err != nil {
		return err
	}
	s.rows[userID] = settings
	return nil
}

func newReminderTestHandler(t *testing.T) (*Handler, *fakeSettingsStore) {
	t.Helper()
	h := newTestHandler(t)
	store := newFakeSettingsStore()
	h.reminderSettings = store
	return h, store
}

func getReminderSettings(t *testing.T, h *Handler) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.handleReminderSettings(rec, authenticatedTestRequest(http.MethodGet, "/ui/reminder", nil))
	return rec
}

func postReminderSettings(t *testing.T, h *Handler, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := authenticatedTestRequest(http.MethodPost, "/ui/reminder", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.handleReminderSettingsSave(rec, req)
	return rec
}

func reminderView(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) reminderSettingsView {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d, body: %s", rec.Code, wantStatus, rec.Body.String())
	}
	got := decodeEnvelope[reminderSettingsView](t, rec)
	if got.View != "reminder" {
		t.Fatalf("view = %q, want reminder", got.View)
	}
	return got.Data
}

// A user with no stored row sees the defaults — disabled, 05:30, the process zone.
func TestReminderSettingsGetRendersDefaults(t *testing.T) {
	local := time.Local
	t.Cleanup(func() { time.Local = local })
	time.Local = mustLoadLocation(t, "Asia/Tokyo")
	h, _ := newReminderTestHandler(t)

	got := reminderView(t, getReminderSettings(t, h), http.StatusOK)
	if want := (reminderSettingsView{Time: "05:30", Timezone: "Asia/Tokyo", Telegram: true}); got != want {
		t.Errorf("defaults = %+v, want %+v", got, want)
	}
}

func TestReminderSettingsUnavailableWithoutStore(t *testing.T) {
	h := newTestHandler(t)
	if rec := getReminderSettings(t, h); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET status = %d, want 503", rec.Code)
	}
	if rec := postReminderSettings(t, h, nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST status = %d, want 503", rec.Code)
	}
}

// A saved row renders its own values, not the defaults.
func TestReminderSettingsGetRendersSavedValues(t *testing.T) {
	h, store := newReminderTestHandler(t)
	if err := store.Save(t.Context(), 0, domain.ReminderSettings{Enabled: true, MinuteOfDay: 1350, Timezone: "America/St_Johns"}); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	got := reminderView(t, getReminderSettings(t, h), http.StatusOK)
	if want := (reminderSettingsView{Enabled: true, Time: "22:30", Timezone: "America/St_Johns"}); got != want {
		t.Errorf("saved = %+v, want %+v", got, want)
	}
}

// A valid submission persists through the store and confirms with the persisted values.
func TestReminderSettingsPostValidPersistsAndConfirms(t *testing.T) {
	h, store := newReminderTestHandler(t)
	got := reminderView(t, postReminderSettings(t, h, url.Values{"enabled": {"on"}, "time": {"07:15"}, "timezone": {"America/Bogota"}}), http.StatusOK)
	if want := (reminderSettingsView{Enabled: true, Time: "07:15", Timezone: "America/Bogota", Saved: true, Telegram: true}); got != want {
		t.Errorf("confirmation = %+v, want %+v", got, want)
	}
	persisted, err := store.Get(t.Context(), 0)
	if err != nil {
		t.Fatalf("store.Get: %v", err)
	}
	if want := (domain.ReminderSettings{Enabled: true, MinuteOfDay: 7*60 + 15, Timezone: "America/Bogota", Telegram: true}); persisted != want {
		t.Fatalf("persisted settings = %+v, want %+v", persisted, want)
	}
}

// Invalid input is rejected with a message, the submitted values come back for
// the form, and the prior row is untouched.
func TestReminderSettingsPostInvalidKeepsPriorSettings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		form  url.Values
		check func(reminderSettingsView) bool
	}{
		{"time", url.Values{"enabled": {"on"}, "time": {"5:30"}, "timezone": {"Asia/Taipei"}}, func(v reminderSettingsView) bool {
			return strings.Contains(v.Error, "HH:MM") && v.Time == "5:30"
		}},
		{"timezone", url.Values{"time": {"05:30"}, "timezone": {"+8"}}, func(v reminderSettingsView) bool {
			return strings.Contains(v.Error, "Asia/Taipei") && v.Timezone == "+8"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, store := newReminderTestHandler(t)
			prior := domain.ReminderSettings{Enabled: true, MinuteOfDay: 600, Timezone: "Asia/Taipei"}
			if err := store.Save(t.Context(), 0, prior); err != nil {
				t.Fatalf("seed settings: %v", err)
			}
			got := reminderView(t, postReminderSettings(t, h, tc.form), http.StatusUnprocessableEntity)
			if got.Saved || !tc.check(got) {
				t.Errorf("rejection = %+v, want the error and the submitted values", got)
			}
			if persisted, err := store.Get(t.Context(), 0); err != nil || persisted != prior {
				t.Fatalf("store after invalid submit = %+v (%v), want %+v", persisted, err, prior)
			}
		})
	}
}

// Non-dev mode so requireAuth's real cookie arm runs: no session and no
// init_data header must deny both GET and POST.
func TestReminderSettingsRequireAuth(t *testing.T) {
	h := newGuestTestHandler(t, false)
	h.reminderSettings = newFakeSettingsStore()

	for _, tc := range []struct {
		name   string
		method string
		fn     func(*httptest.ResponseRecorder, *http.Request)
	}{
		{"GET", http.MethodGet, func(rec *httptest.ResponseRecorder, req *http.Request) { h.handleReminderSettings(rec, req) }},
		{"POST", http.MethodPost, func(rec *httptest.ResponseRecorder, req *http.Request) { h.handleReminderSettingsSave(rec, req) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.fn(rec, httptest.NewRequest(tc.method, "/ui/reminder", nil))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("unauthenticated %s status = %d, want 401", tc.method, rec.Code)
			}
		})
	}
}

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
