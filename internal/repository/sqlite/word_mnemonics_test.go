package sqlite

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
)

func TestWordMnemonicKeepsLatestPerLearnerAndLocale(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	at := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	first := learner.Mnemonic{
		Tip:      "first",
		Examples: []learner.MnemonicExample{{Target: "水を飲みます。", Reading: "みずをのみます。", Meaning: "喝水。"}},
		Created:  at,
	}
	second := learner.Mnemonic{Tip: "second", Examples: []learner.MnemonicExample{}, Created: at.Add(time.Hour)}

	if _, found, err := s.WordMnemonic(ctx, 7, "水\tみず", "zh-TW"); err != nil || found {
		t.Fatalf("empty store: found %v, err %v", found, err)
	}
	for _, m := range []learner.Mnemonic{first, second} {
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
		want   learner.Mnemonic
		found  bool
	}{
		{"a second save replaces the first", 7, "zh-TW", second, true},
		{"each language keeps its own", 7, "en", first, true},
		{"other learners see nothing", 8, "zh-TW", learner.Mnemonic{}, false},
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

func TestWordMnemonicReadsRowsSavedByEarlierVersions(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.db.ExecContext(t.Context(),
		`INSERT INTO word_mnemonics(user_id, item_key, locale, body, created_at) VALUES(7,'水','en',?,'2026-12-15T08:00:00Z')`,
		`{"tip":"a tap","examples":[{"Japanese":"水です。","Reading":"みずです。","Meaning":"It is water."}]}`); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.WordMnemonic(t.Context(), 7, "水", "en")
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	if want := []learner.MnemonicExample{{Target: "水です。", Reading: "みずです。", Meaning: "It is water."}}; !reflect.DeepEqual(got.Examples, want) {
		t.Errorf("examples = %+v, want %+v", got.Examples, want)
	}
}
