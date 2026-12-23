package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reminder"
)

// storeFake keeps everything in memory.
type storeFake struct {
	key  []byte
	subs []domain.PushSubscription
}

func (f *storeFake) PushKey(_ context.Context, candidate []byte) ([]byte, error) {
	if f.key == nil {
		f.key = candidate
	}
	return f.key, nil
}

func (f *storeFake) PutPushSubscription(_ context.Context, sub domain.PushSubscription) error {
	f.subs = append(f.subs, sub)
	return nil
}

func (f *storeFake) PushSubscriptions(_ context.Context, userID int64, _ time.Time) ([]domain.PushSubscription, error) {
	var subs []domain.PushSubscription
	for _, sub := range f.subs {
		if sub.UserID == userID {
			subs = append(subs, sub)
		}
	}
	return subs, nil
}

func (f *storeFake) DeletePushSubscription(_ context.Context, sessionID, _ string) error {
	f.subs = slices.DeleteFunc(f.subs, func(sub domain.PushSubscription) bool { return sub.SessionID == sessionID })
	return nil
}

// pushServiceSpy answers each device's path with its status and records who
// was sent to.
type pushServiceSpy struct {
	*httptest.Server
	status map[string]int
	sent   []string
}

func newPushServiceSpy(t *testing.T, status map[string]int) *pushServiceSpy {
	t.Helper()
	p := &pushServiceSpy{status: status}
	p.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		device := r.URL.Path[1:]
		p.sent = append(p.sent, device)
		w.WriteHeader(p.status[device])
	}))
	t.Cleanup(p.Close)
	return p
}

func newService(t *testing.T, store *storeFake, service *pushServiceSpy) *Service {
	t.Helper()
	s, err := New(t.Context(), store, "https://app.example", service.Client())
	if err != nil {
		t.Fatal(err)
	}
	for device := range service.status {
		key, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		sub := domain.PushSubscription{SessionID: device, UserID: 1, Endpoint: service.URL + "/" + device, P256dh: key.PublicKey().Bytes(), Auth: make([]byte, 16)}
		if err := s.Subscribe(t.Context(), sub); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestSendReminderAcrossDevices(t *testing.T) {
	tests := []struct {
		name     string
		status   map[string]int
		wantErr  error
		wantLeft []string
	}{
		{name: "every device", status: map[string]int{"laptop": 201, "phone": 201}, wantLeft: []string{"laptop", "phone"}},
		{name: "one uninstalled", status: map[string]int{"laptop": 201, "phone": 410}, wantLeft: []string{"laptop"}},
		{name: "one down", status: map[string]int{"laptop": 201, "phone": 500}, wantLeft: []string{"laptop", "phone"}},
		{name: "all uninstalled", status: map[string]int{"phone": 404}, wantErr: reminder.ErrNoDevice},
		{name: "none", wantErr: reminder.ErrNoDevice},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := newPushServiceSpy(t, tt.status)
			s := newService(t, &storeFake{}, service)
			if err := s.SendReminder(t.Context(), 1, "3 due\n2/7 days", "Open"); !errors.Is(err, tt.wantErr) {
				t.Fatalf("SendReminder() = %v, want %v", err, tt.wantErr)
			}
			if len(service.sent) != len(tt.status) {
				t.Errorf("sent to %v", service.sent)
			}
			left, err := s.Devices(t.Context(), 1)
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(left)
			if !slices.Equal(left, tt.wantLeft) {
				t.Errorf("devices left = %v, want %v", left, tt.wantLeft)
			}
		})
	}
}

func TestSendReminderFailsWhenEveryDeviceIsDown(t *testing.T) {
	s := newService(t, &storeFake{}, newPushServiceSpy(t, map[string]int{"phone": 500}))
	if err := s.SendReminder(t.Context(), 1, "3 due", "Open"); err == nil || errors.Is(err, reminder.ErrNoDevice) {
		t.Errorf("SendReminder() = %v, want an error worth trying again", err)
	}
}

func TestSendTestReachesOnlyTheDeviceThatAsked(t *testing.T) {
	service := newPushServiceSpy(t, map[string]int{"laptop": 201, "phone": 201})
	s := newService(t, &storeFake{}, service)
	if err := s.SendTest(t.Context(), 1, "phone", "It works"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(service.sent, []string{"phone"}) {
		t.Errorf("sent to %v, want the phone only", service.sent)
	}
}

func TestSubscribeRefusesWhatNoBrowserSends(t *testing.T) {
	store := &storeFake{}
	s := newService(t, store, newPushServiceSpy(t, nil))
	if err := s.Subscribe(t.Context(), domain.PushSubscription{SessionID: "phone", UserID: 1, Endpoint: "http://192.168.1.1/"}); err == nil || len(store.subs) != 0 {
		t.Errorf("Subscribe() = %v with %d stored, want it refused", err, len(store.subs))
	}
}

func TestKeySurvivesARestart(t *testing.T) {
	store, service := &storeFake{}, newPushServiceSpy(t, nil)
	if first, second := newService(t, store, service).PublicKey(), newService(t, store, service).PublicKey(); first != second {
		t.Errorf("key changed from %s to %s, which would end every subscription", first, second)
	}
}
