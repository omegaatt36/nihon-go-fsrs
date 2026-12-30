package sqlite

import (
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/access"
)

func TestIdentityBelongsToOneLearner(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	id := access.LinkedIdentity{UserID: 1, Issuer: "https://id.example", Subject: "a", Label: "old@example.com", LinkedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}

	link := func(id access.LinkedIdentity, want bool) {
		t.Helper()
		if linked, err := s.LinkIdentity(ctx, id); err != nil || linked != want {
			t.Fatalf("LinkIdentity(%+v) = %v, %v, want %v", id, linked, err, want)
		}
	}
	link(id, true)
	id.Label = "new@example.com"
	link(id, true)
	other := id
	other.UserID, other.Label = 2, "stolen@example.com"
	link(other, false)

	if userID, ok, err := s.IdentityUser(ctx, id.Issuer, id.Subject); err != nil || !ok || userID != 1 {
		t.Errorf("IdentityUser = %d, %v, %v, want 1", userID, ok, err)
	}
	if _, ok, err := s.IdentityUser(ctx, "https://other.example", id.Subject); err != nil || ok {
		t.Errorf("the same subject at another issuer is linked: %v, %v", ok, err)
	}
	identities, err := s.UserIdentities(ctx, 1)
	if err != nil || len(identities) != 1 {
		t.Fatalf("UserIdentities = %+v, %v, want one", identities, err)
	}
	id.ID = identities[0].ID
	if identities[0] != id {
		t.Errorf("identity = %+v, want %+v", identities[0], id)
	}
	if removed, err := s.UnlinkIdentity(ctx, 2, id.ID); err != nil || removed {
		t.Errorf("another learner unlinked it: %v, %v", removed, err)
	}
	if removed, err := s.UnlinkIdentity(ctx, 1, id.ID); err != nil || !removed {
		t.Errorf("UnlinkIdentity = %v, %v, want removed", removed, err)
	}
	link(other, true)
}
