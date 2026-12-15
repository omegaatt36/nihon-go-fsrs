package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestLiveSessionTranscript(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	start := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)

	id, err := s.StartLiveSession(ctx, 7, start, "live-model", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.StartLiveSession(ctx, 8, start.Add(time.Minute), "live-model", "prompt")
	if err != nil {
		t.Fatal(err)
	}

	short := []domain.LiveTurn{{Role: "model", Text: "「食べる」は？"}}
	long := append(short, domain.LiveTurn{Role: "user", Text: "たべる"})

	tests := []struct {
		name   string
		userID int64
		id     int64
		turns  []domain.LiveTurn
		wantOK bool
		want   int
	}{
		{"owner saves", 7, id, short, true, 1},
		{"longer replaces", 7, id, long, true, 2},
		{"delayed shorter upload is ignored", 7, id, short, true, 2},
		{"other user cannot write", 9, id, short, false, 2},
		{"unknown session", 7, 999, short, false, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, err := s.SaveLiveTranscript(ctx, tt.userID, tt.id, tt.turns)
			if err != nil || ok != tt.wantOK {
				t.Fatalf("SaveLiveTranscript = %v, %v; want %v", ok, err, tt.wantOK)
			}
			got, err := s.RecentLiveSessions(ctx, 10)
			if err != nil {
				t.Fatal(err)
			}
			for _, ls := range got {
				if ls.ID == id && len(ls.Turns) != tt.want {
					t.Errorf("stored turns = %d, want %d", len(ls.Turns), tt.want)
				}
			}
		})
	}

	got, err := s.RecentLiveSessions(ctx, 1)
	if err != nil || len(got) != 1 || got[0].ID != other || got[0].SystemInstruction != "prompt" || !got[0].StartedAt.Equal(start.Add(time.Minute)) {
		t.Fatalf("newest session = %+v, err %v; want id %d first", got, err, other)
	}
}

func TestPracticedMission(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	check := func(user int64, since time.Time, want bool) {
		t.Helper()
		got, err := s.PracticedMission(ctx, user, since)
		if err != nil || got != want {
			t.Fatalf("got %t, %v, want %t", got, err, want)
		}
	}
	turns := []domain.LiveTurn{{Role: "model", Text: "こんにちは"}, {Role: "user", Text: "はい"}}
	for _, prompt := range []string{"free", domain.MissionPrefix + "cafe"} {
		id, err := s.StartLiveSession(ctx, 7, start, "test", prompt)
		if err != nil {
			t.Fatal(err)
		}
		for i := range turns {
			if _, err := s.SaveLiveTranscript(ctx, 7, id, turns[:i+1]); err != nil {
				t.Fatal(err)
			}
			check(7, start, prompt != "free" && i == 1)
		}
	}
	check(8, start, false)
	check(7, start.Add(time.Second), false)
}
