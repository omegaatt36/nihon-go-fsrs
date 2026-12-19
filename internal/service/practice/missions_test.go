package practice

import (
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestPersonalMissions(t *testing.T) {
	words := []domain.Word{{Kanji: "袋", Kana: "ふくろ"}, {Kanji: "水", Kana: "みず"}, {Kanji: "弁当", Kana: "べんとう"}}
	repo := &stubProgressRepository{marks: map[string]string{words[0].ItemKey(): domain.MarkWeak, words[1].ItemKey(): domain.MarkKnown}, due: []study.Progress{{ItemKey: words[2].ItemKey()}}}
	d := NewDigester(NewScheduler(repo), words, nil)
	plans := d.Missions(t.Context(), 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	top := plans[0]
	if top.ID != "convenience_store" || len(top.Targets) != 2 || !top.Targets[0].Weak || !top.Targets[1].Due {
		t.Fatalf("unexpected recommendation: %+v", top)
	}
	for _, p := range plans {
		if p.Pattern == "" || len(p.Targets) > 5 {
			t.Fatalf("bad plan: %+v", p)
		}
		for _, target := range p.Items() {
			if target.Key == words[1].ItemKey() {
				t.Fatal("known word recommended")
			}
		}
	}
}

func TestColdMissionRotation(t *testing.T) {
	d := NewDigester(nil, nil, nil)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := d.Missions(t.Context(), 0, day)
	b := d.Missions(t.Context(), 0, day.AddDate(0, 0, 1))
	if len(a) != 7 || a[0].ID == b[0].ID || len(a[0].Targets) != 0 {
		t.Fatalf("bad rotation: %+v", a)
	}
}

func TestMissionsPreferTextbookWords(t *testing.T) {
	words := []domain.Word{{Kanji: "袋", Kana: "ふくろ"}, {Kanji: "駅", Kana: "えき"}, {Kanji: "右", Kana: "みぎ"}}
	repo := &stubProgressRepository{marks: map[string]string{words[0].ItemKey(): domain.MarkWeak}}
	d := NewDigester(NewScheduler(repo), words, nil)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if plans := d.Missions(t.Context(), 1, day); plans[0].ID != "convenience_store" {
		t.Fatalf("without a book, top = %s, want the weak word's scene", plans[0].ID)
	}
	inBook := map[string]bool{words[1].ItemKey(): true, words[2].ItemKey(): true}
	plans := d.MissionsFor(t.Context(), 1, day, inBook)
	if top := plans[0]; top.ID != "directions" || len(top.Targets) != 2 {
		t.Fatalf("with a book, top = %+v, want directions with both book words", top)
	}
}
