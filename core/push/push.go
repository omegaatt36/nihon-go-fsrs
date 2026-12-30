// Package push sends browser notifications to the devices a learner turned them on for.
package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/reminder"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpush"
)

const reminderTTL = 12 * time.Hour

// Subscription is one device, known by the session it signed in with.
type Subscription struct {
	SessionID string
	UserID    int64
	Endpoint  string
	P256dh    []byte
	Auth      []byte
}

// Store keeps the subscriptions. PushKey saves candidate as the server's key the first time
// and returns the saved one from then on.
type Store interface {
	PushKey(ctx context.Context, candidate []byte) ([]byte, error)
	PutPushSubscription(ctx context.Context, sub Subscription) error
	PushSubscriptions(ctx context.Context, userID int64, now time.Time) ([]Subscription, error)
	DeletePushSubscription(ctx context.Context, sessionID, endpoint string) error
}

type Service struct {
	store  Store
	sender *webpush.Sender
	now    func() time.Time
}

func New(ctx context.Context, store Store, contact string, client *http.Client) (*Service, error) {
	candidate, err := webpush.NewKey()
	if err != nil {
		return nil, err
	}
	key, err := store.PushKey(ctx, candidate)
	if err != nil {
		return nil, err
	}
	sender, err := webpush.New(key, contact, client)
	if err != nil {
		return nil, err
	}
	return &Service{store: store, sender: sender, now: time.Now}, nil
}

func (s *Service) PublicKey() string { return s.sender.PublicKey() }

func (s *Service) Subscribe(ctx context.Context, sub Subscription) error {
	if err := subscription(sub).Validate(); err != nil {
		return err
	}
	return s.store.PutPushSubscription(ctx, sub)
}

func (s *Service) Unsubscribe(ctx context.Context, sessionID string) error {
	return s.store.DeletePushSubscription(ctx, sessionID, "")
}

func (s *Service) Devices(ctx context.Context, userID int64) ([]string, error) {
	subs, err := s.store.PushSubscriptions(ctx, userID, s.now())
	if err != nil {
		return nil, err
	}
	sessions := make([]string, 0, len(subs))
	for _, sub := range subs {
		sessions = append(sessions, sub.SessionID)
	}
	return sessions, nil
}

func (s *Service) SendReminder(ctx context.Context, userID int64, text, _ string) error {
	title, body, _ := strings.Cut(text, "\n")
	return s.notify(ctx, userID, "", title, body)
}

func (s *Service) SendTest(ctx context.Context, userID int64, sessionID, title string) error {
	return s.notify(ctx, userID, sessionID, title, "")
}

func (s *Service) notify(ctx context.Context, userID int64, onlySession, title, body string) error {
	subs, err := s.store.PushSubscriptions(ctx, userID, s.now())
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{"title": title, "body": body})
	if err != nil {
		return fmt.Errorf("push: encode notification: %w", err)
	}
	sent := false
	var failures []error
	for _, sub := range subs {
		if onlySession != "" && sub.SessionID != onlySession {
			continue
		}
		err := s.sender.Send(ctx, subscription(sub), payload, reminderTTL)
		switch {
		case err == nil:
			sent = true
		case errors.Is(err, webpush.ErrGone):
			slog.InfoContext(ctx, "browser dropped its notifications", "user_id", userID, "session_id", sub.SessionID)
			if err := s.store.DeletePushSubscription(ctx, sub.SessionID, sub.Endpoint); err != nil {
				slog.WarnContext(ctx, "failed to forget a push subscription", "user_id", userID, "error", err)
			}
		default:
			failures = append(failures, err)
		}
	}
	switch {
	case sent:
		if len(failures) > 0 {
			slog.WarnContext(ctx, "notification missed some devices", "user_id", userID, "error", errors.Join(failures...))
		}
		return nil
	case len(failures) > 0:
		return errors.Join(failures...)
	default:
		return reminder.ErrNoDevice
	}
}

func subscription(sub Subscription) webpush.Subscription {
	return webpush.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}
}
