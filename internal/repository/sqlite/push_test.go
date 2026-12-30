package sqlite

import (
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestPushSubscriptionsEndWithTheirSession(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t)
	defer s.Close()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	signIn := func(id string, userID int64, expires time.Time) {
		t.Helper()
		if err := s.PutSession(ctx, access.Session{ID: id, UserID: userID, CreatedAt: now, LastUsedAt: now, ExpiresAt: expires}, "hash-"+id); err != nil {
			t.Fatal(err)
		}
	}
	subscribe := func(id, endpoint string, userID int64) {
		t.Helper()
		if err := s.PutPushSubscription(ctx, domain.PushSubscription{SessionID: id, UserID: userID, Endpoint: endpoint, P256dh: []byte("key"), Auth: []byte("auth")}); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(step string, want ...string) {
		t.Helper()
		subs, err := s.PushSubscriptions(ctx, 1, now)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, sub := range subs {
			got = append(got, sub.SessionID+" "+sub.Endpoint)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: subscriptions = %v, want %v", step, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: subscriptions = %v, want %v", step, got, want)
			}
		}
	}

	signIn("laptop", 1, now.Add(time.Hour))
	signIn("phone", 1, now.Add(time.Hour))
	signIn("other", 2, now.Add(time.Hour))
	signIn("expired", 1, now)
	subscribe("laptop", "https://push.example/a", 1)
	subscribe("phone", "https://push.example/b", 1)
	subscribe("other", "https://push.example/c", 2)
	subscribe("expired", "https://push.example/d", 1)
	expect("subscribed", "laptop https://push.example/a", "phone https://push.example/b")

	subscribe("laptop", "https://push.example/a2", 1)
	expect("a device subscribed again", "laptop https://push.example/a2", "phone https://push.example/b")

	if err := s.DeletePushSubscription(ctx, "laptop", "https://push.example/a"); err != nil {
		t.Fatal(err)
	}
	expect("its old endpoint reported gone", "laptop https://push.example/a2", "phone https://push.example/b")

	subscribe("laptop", "https://push.example/b", 1)
	expect("the phone's endpoint moved to another session", "laptop https://push.example/b")

	if err := s.DeletePushSubscription(ctx, "laptop", ""); err != nil {
		t.Fatal(err)
	}
	expect("turned off")

	subscribe("laptop", "https://push.example/a", 1)
	if _, err := s.DeleteSession(ctx, 1, "laptop"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_subscriptions WHERE user_id=1`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Errorf("%d subscriptions left after signing out, want only the expired session's", left)
	}
	if err := s.PurgeSessions(ctx, now); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_subscriptions WHERE user_id=1`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d subscriptions left after the purge (%v), want none", left, err)
	}
}

func TestPushKeyIsKept(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t)
	defer s.Close()
	for _, candidate := range []string{"first", "second"} {
		if key, err := s.PushKey(ctx, []byte(candidate)); err != nil || string(key) != "first" {
			t.Errorf("PushKey(%s) = %q, %v, want first", candidate, key, err)
		}
	}
}
