package webapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// pushFake keeps one learner's subscriptions in memory.
type pushFake struct {
	subs   []domain.PushSubscription
	tested []string
	err    error
}

func (f *pushFake) PublicKey() string { return "server-key" }

func (f *pushFake) Subscribe(_ context.Context, sub domain.PushSubscription) error {
	if f.err == nil {
		f.subs = append(f.subs, sub)
	}
	return f.err
}

func (f *pushFake) Unsubscribe(_ context.Context, sessionID string) error {
	for i, sub := range f.subs {
		if sub.SessionID == sessionID {
			f.subs = append(f.subs[:i], f.subs[i+1:]...)
			break
		}
	}
	return f.err
}

func (f *pushFake) Devices(context.Context, int64) ([]string, error) {
	var sessions []string
	for _, sub := range f.subs {
		sessions = append(sessions, sub.SessionID)
	}
	return sessions, nil
}

func (f *pushFake) SendTest(_ context.Context, _ int64, sessionID, _ string) error {
	f.tested = append(f.tested, sessionID)
	return f.err
}

func newPushHandler(t *testing.T) (*Handler, *pushFake) {
	t.Helper()
	h, _ := newTestHandlerWithStore(t)
	push := &pushFake{}
	h.push, h.reminderSettings = push, newFakeSettingsStore()
	return h, push
}

func pushRequest(t *testing.T, h *Handler, cookie string, form url.Values) (int, reminderSettingsView) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/ui/api/reminder/push", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	h.handleReminderPush(rec, req)
	if rec.Code == http.StatusBadRequest || rec.Code == http.StatusForbidden || rec.Code == http.StatusServiceUnavailable {
		return rec.Code, reminderSettingsView{}
	}
	return rec.Code, decodeEnvelope[reminderSettingsView](t, rec).Data
}

func subscribeForm() url.Values {
	return url.Values{"action": {"subscribe"}, "endpoint": {"https://push.example/1"}, "p256dh": {"a2V5"}, "auth": {"YXV0aA"}}
}

func TestNotificationsBelongToTheDeviceThatAsked(t *testing.T) {
	h, push := newPushHandler(t)
	phone, laptop := startSession(t, h.sessions, 42), startSession(t, h.sessions, 42)

	status, view := pushRequest(t, h, phone, subscribeForm())
	if status != http.StatusOK || !view.PushOn || view.PushDevices != 1 || view.PushKey != "server-key" || view.Notice == "" {
		t.Fatalf("subscribe = %d %+v, want it on", status, view)
	}
	if got := push.subs[0]; got.UserID != 42 || got.Endpoint != "https://push.example/1" || string(got.P256dh) != "key" || string(got.Auth) != "auth" {
		t.Errorf("subscription = %+v", got)
	}

	if _, view = pushRequest(t, h, laptop, url.Values{"action": {"test"}}); view.PushOn || view.PushDevices != 1 {
		t.Errorf("laptop sees %+v, want notifications on elsewhere only", view)
	}
	if _, view = pushRequest(t, h, phone, url.Values{"action": {"unsubscribe"}}); view.PushOn || view.PushDevices != 0 {
		t.Errorf("after turning off = %+v", view)
	}
}

func TestPushRequestsThatAreRefused(t *testing.T) {
	badKey := subscribeForm()
	badKey.Set("p256dh", "not base64!")
	tests := []struct {
		name string
		form url.Values
		off  bool
		want int
	}{
		{name: "bad key", form: badKey, want: http.StatusBadRequest},
		{name: "unknown action", form: url.Values{"action": {"other"}}, want: http.StatusBadRequest},
		{name: "server sends none", form: subscribeForm(), off: true, want: http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, push := newPushHandler(t)
			if tt.off {
				h.push = nil
			}
			if status, _ := pushRequest(t, h, startSession(t, h.sessions, 42), tt.form); status != tt.want || len(push.subs) != 0 {
				t.Errorf("status = %d with %d subscriptions, want %d with none", status, len(push.subs), tt.want)
			}
		})
	}
}

func TestPushFailuresAreExplained(t *testing.T) {
	h, push := newPushHandler(t)
	push.err = errors.New("push service down")
	cookie := startSession(t, h.sessions, 42)
	for _, form := range []url.Values{subscribeForm(), {"action": {"unsubscribe"}}, {"action": {"test"}}} {
		if _, view := pushRequest(t, h, cookie, form); view.Error == "" || view.Notice != "" {
			t.Errorf("%s: view = %+v, want an error", form.Get("action"), view)
		}
	}
}

func TestTelegramRemindersAreChosenOnlyWhereThereIsABot(t *testing.T) {
	form := url.Values{"enabled": {"on"}, "time": {"06:30"}, "timezone": {"UTC"}}
	for _, bot := range []bool{true, false} {
		h, store := newReminderTestHandler(t)
		h.botSignIn = bot
		rec := postReminderSettings(t, h, form)
		view := decodeEnvelope[reminderSettingsView](t, rec).Data
		if view.HasTelegram != bot {
			t.Errorf("bot %v: offered Telegram = %v", bot, view.HasTelegram)
		}
		// Unticked with a bot; without one the default stays.
		for userID, saved := range store.rows {
			if saved.Telegram == bot {
				t.Errorf("bot %v: learner %d saved Telegram = %v", bot, userID, saved.Telegram)
			}
		}
		if len(store.rows) != 1 {
			t.Fatalf("saved %d rows", len(store.rows))
		}
	}
}
