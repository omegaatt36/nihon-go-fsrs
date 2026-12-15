package sqlite

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestWordMnemonicKeepsLatestPerLearnerAndLocale(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	at := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	first := domain.WordMnemonic{
		Tip:      "first",
		Examples: []domain.MnemonicExample{{Japanese: "水を飲みます。", Reading: "みずをのみます。", Meaning: "喝水。"}},
		Created:  at,
	}
	second := domain.WordMnemonic{Tip: "second", Examples: []domain.MnemonicExample{}, Created: at.Add(time.Hour)}

	if _, found, err := s.WordMnemonic(ctx, 7, "水\tみず", "zh-TW"); err != nil || found {
		t.Fatalf("empty store: found %v, err %v", found, err)
	}
	for _, m := range []domain.WordMnemonic{first, second} {
		if err := s.SaveWordMnemonic(ctx, 7, "水\tみず", "zh-TW", m); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveWordMnemonic(ctx, 7, "水\tみず", "en", first); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		userID int64
		locale string
		want   domain.WordMnemonic
		found  bool
	}{
		{"a second save replaces the first", 7, "zh-TW", second, true},
		{"each language keeps its own", 7, "en", first, true},
		{"other learners see nothing", 8, "zh-TW", domain.WordMnemonic{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found, err := s.WordMnemonic(ctx, tt.userID, "水\tみず", tt.locale)
			if err != nil {
				t.Fatal(err)
			}
			if found != tt.found || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v (found %v), want %+v (found %v)", got, found, tt.want, tt.found)
			}
		})
	}
}
