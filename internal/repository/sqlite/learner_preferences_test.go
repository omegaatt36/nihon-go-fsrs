package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestLearnerPreferencesRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	if _, found, err := s.LearnerPreferences(ctx, 1); err != nil || found {
		t.Fatalf("missing row = found %v, err %v; want found=false", found, err)
	}
	in := domain.LearnerPreferences{Settings: []byte(`{"kana":{"input":"type"}}`), Prefs: []byte(`{"sessionLength":20}`)}
	if err := s.SaveLearnerPreferences(ctx, 1, in); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.LearnerPreferences(ctx, 1)
	if err != nil || !found {
		t.Fatalf("LearnerPreferences = found %v, err %v", found, err)
	}
	if string(got.Settings) != string(in.Settings) || string(got.Prefs) != string(in.Prefs) {
		t.Errorf("round trip = %s / %s, want %s / %s", got.Settings, got.Prefs, in.Settings, in.Prefs)
	}

	updated := domain.LearnerPreferences{Settings: []byte(`{"cloze":{"input":"type"}}`), Prefs: []byte(`{"autoNext":false}`)}
	if err := s.SaveLearnerPreferences(ctx, 1, updated); err != nil {
		t.Fatal(err)
	}
	got, _, err = s.LearnerPreferences(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Settings) != string(updated.Settings) || string(got.Prefs) != string(updated.Prefs) {
		t.Errorf("update = %s / %s, want %s / %s", got.Settings, got.Prefs, updated.Settings, updated.Prefs)
	}
}

func TestGuestPurgeRemovesLearnerPreferences(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	p := domain.LearnerPreferences{Settings: []byte(`{}`), Prefs: []byte(`{}`)}
	if err := s.SaveLearnerPreferences(ctx, -2, p); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLearnerPreferences(ctx, 2, p); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteGuestProgressBefore(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.LearnerPreferences(ctx, -2); err != nil || found {
		t.Errorf("guest preferences found=%v err=%v, want purged", found, err)
	}
	if _, found, err := s.LearnerPreferences(ctx, 2); err != nil || !found {
		t.Errorf("Telegram preferences found=%v err=%v, want kept", found, err)
	}
}
