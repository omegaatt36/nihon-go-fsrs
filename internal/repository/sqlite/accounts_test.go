package sqlite

import (
	"strconv"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
)

var _ access.Store = (*Store)(nil)

func putRequest(t *testing.T, s *Store, subject string, at time.Time) (stored bool) {
	t.Helper()
	stored, err := s.PutJoinRequest(t.Context(), domain.JoinRequest{Issuer: "https://id.example", Subject: subject, Email: subject + "@example.com", RequestedAt: at}, 3)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestJoinRequestCapCountsWaitingOnly(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i := range 3 {
		if !putRequest(t, s, strconv.Itoa(i), now) {
			t.Fatalf("request %d was refused", i)
		}
	}
	if putRequest(t, s, "over", now) {
		t.Error("a request over the cap was stored")
	}
	if ok, err := s.DeclineJoinRequest(t.Context(), 1, domain.AccessEvent{At: now, Action: domain.AccessDecline}); err != nil || !ok {
		t.Fatalf("decline = %v, %v", ok, err)
	}
	if !putRequest(t, s, "next", now) {
		t.Error("declining one did not make room")
	}
	if putRequest(t, s, "0", now) {
		t.Error("a declined person asked again")
	}
}

func TestApproveJoinRequestSettlesItOnce(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	putRequest(t, s, "a", now)
	putRequest(t, s, "b", now)
	approve := func(id, userID int64) bool {
		t.Helper()
		ok, err := s.ApproveJoinRequest(t.Context(), id, domain.AccessEvent{At: now, AdminID: 1, Action: domain.AccessApprove, UserID: userID})
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !approve(1, 100) || approve(1, 101) {
		t.Fatal("a request should be approved exactly once")
	}
	if userID, ok, err := s.IdentityUser(t.Context(), "https://id.example", "a"); err != nil || !ok || userID != 100 {
		t.Errorf("identity belongs to %d, %v, %v", userID, ok, err)
	}
	if a, ok, err := s.AccountAccess(t.Context(), 100); err != nil || !ok || a != (domain.AccountAccess{UserID: 100, ApprovedAt: now}) {
		t.Errorf("account = %+v, %v, %v", a, ok, err)
	}
	// The visitor's sign-in was linked to an account while the request waited.
	if _, err := s.LinkIdentity(t.Context(), domain.Identity{UserID: 7, Issuer: "https://id.example", Subject: "b", LinkedAt: now}); err != nil {
		t.Fatal(err)
	}
	if approve(2, 102) {
		t.Error("approval took a sign-in away from its account")
	}
	if _, ok, _ := s.AccountAccess(t.Context(), 102); ok {
		t.Error("approval left an account nobody can sign in to")
	}
	// An ID that is somehow taken must not be handed to a stranger.
	putRequest(t, s, "c", now)
	if ok, err := s.ApproveJoinRequest(t.Context(), 3, domain.AccessEvent{At: now, UserID: 100}); err == nil || ok {
		t.Errorf("approving into a taken account = %v, %v, want an error", ok, err)
	}
	if _, ok, _ := s.JoinRequest(t.Context(), "https://id.example", "c"); !ok {
		t.Error("a failed approval lost the request")
	}
}

func TestSuspensionDeletesCredentials(t *testing.T) {
	s := openTestStore(t)
	now := time.Now()
	for _, userID := range []int64{2, 3} {
		id := strconv.FormatInt(userID, 10)
		putTestSession(t, s, id, userID, now, now.Add(time.Hour))
		if err := s.PutPushSubscription(t.Context(), domain.PushSubscription{SessionID: "id-" + id, UserID: userID, Endpoint: "https://push.example/" + id, P256dh: []byte("key"), Auth: []byte("auth")}); err != nil {
			t.Fatal(err)
		}
		if err := s.PutCode(t.Context(), id, userID, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := s.PutAccessToken(t.Context(), domain.AccessToken{ID: id, UserID: userID, CreatedAt: now}, id); err != nil {
			t.Fatal(err)
		}
		if err := s.PutOAuthGrant(t.Context(), domain.OAuthGrant{ID: id, UserID: userID, CreatedAt: now, ExpiresAt: now, LastUsedAt: now}, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutAccountAccess(t.Context(), domain.AccountAccess{UserID: 2, SuspendedAt: now}, domain.AccessEvent{At: now, Action: domain.AccessSuspend, UserID: 2}, true); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sessions", "push_subscriptions", "sign_in_codes", "access_tokens", "oauth_grants"} {
		var suspended, other int
		if err := s.db.QueryRow(`SELECT COUNT(*) FILTER (WHERE user_id=2), COUNT(*) FILTER (WHERE user_id=3) FROM `+table).Scan(&suspended, &other); err != nil {
			t.Fatal(err)
		}
		if suspended != 0 || other != 1 {
			t.Errorf("%s: %d rows of the suspended account and %d of another, want 0 and 1", table, suspended, other)
		}
	}
}

func TestPurgeAccess(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	putRequest(t, s, "stale", now.Add(-15*day))
	putRequest(t, s, "waiting", now.Add(-13*day))
	putRequest(t, s, "declined", now.Add(-40*day))
	if _, err := s.DeclineJoinRequest(t.Context(), 3, domain.AccessEvent{At: now.Add(-20 * day), Action: domain.AccessDecline}); err != nil {
		t.Fatal(err)
	}
	purge := func(at time.Time) {
		t.Helper()
		if err := s.PurgeAccess(t.Context(), at.Add(-14*day), at.Add(-30*day), at.Add(-365*day)); err != nil {
			t.Fatal(err)
		}
	}
	has := func(subject string) bool {
		_, ok, err := s.JoinRequest(t.Context(), "https://id.example", subject)
		return ok && err == nil
	}
	purge(now)
	if has("stale") || !has("waiting") || !has("declined") {
		t.Errorf("after purge: stale %v, waiting %v, declined %v", has("stale"), has("waiting"), has("declined"))
	}
	purge(now.Add(11 * day))
	if has("declined") {
		t.Error("a declined request outlived its wait")
	}
	events, err := s.AccessEvents(t.Context(), 10)
	if err != nil || len(events) != 1 || events[0].Label != "declined@example.com" {
		t.Errorf("events = %+v, %v", events, err)
	}
	purge(now.Add(400 * day))
	if events, _ := s.AccessEvents(t.Context(), 10); len(events) != 0 {
		t.Errorf("old events were kept: %+v", events)
	}
}
