package practice

import (
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

var missionTopics = map[string]MissionTopic{
	"convenience_store": {Words: "弁当 袋 水", Pattern: "〜てもいいですか"},
	"directions":        {Words: "駅 右", Pattern: "〜はどこですか"},
}

func TestPersonalMissions(t *testing.T) {
	words := []domain.Word{{Kanji: "袋", Kana: "ふくろ"}, {Kanji: "水", Kana: "みず"}, {Kanji: "弁当", Kana: "べんとう"}}
	repo := &testutil.StubProgressRepository{Marks: map[string]string{words[0].ItemKey(): domain.MarkWeak, words[1].ItemKey(): domain.MarkKnown}, DueRows: []study.Progress{{ItemKey: words[2].ItemKey()}}}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), words, nil, missionTopics)
	plans := d.Missions(t.Context(), 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	top := plans[0]
	if top.ID != "convenience_store" || top.Pattern != missionTopics[top.ID].Pattern || len(top.Targets) != 2 || !top.Targets[0].Weak || !top.Targets[1].Due {
		t.Fatalf("unexpected recommendation: %+v", top)
	}
	for _, p := range plans {
		if len(p.Targets) > 5 {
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
	d := NewDigester(nil, nil, nil, missionTopics)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := d.Missions(t.Context(), 0, day)
	b := d.Missions(t.Context(), 0, day.AddDate(0, 0, 1))
	if len(a) != 7 || a[0].ID == b[0].ID || len(a[0].Targets) != 0 {
		t.Fatalf("bad rotation: %+v", a)
	}
}

func TestMissionsPreferTextbookWords(t *testing.T) {
	words := []domain.Word{{Kanji: "袋", Kana: "ふくろ"}, {Kanji: "駅", Kana: "えき"}, {Kanji: "右", Kana: "みぎ"}}
	repo := &testutil.StubProgressRepository{Marks: map[string]string{words[0].ItemKey(): domain.MarkWeak}}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), words, nil, missionTopics)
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

func TestWeakWordsTakesWeakAndMissedWordsOfAnyTopic(t *testing.T) {
	words := []domain.Word{{Kanji: "傘", Kana: "かさ"}, {Kanji: "猫", Kana: "ねこ"}, {Kanji: "犬", Kana: "いぬ"}, {Kanji: "本", Kana: "ほん"}, {Kanji: "鳥", Kana: "とり"}}
	repo := &testutil.StubProgressRepository{
		Marks: map[string]string{words[0].ItemKey(): domain.MarkWeak, words[3].ItemKey(): domain.MarkKnown},
		Touched: []study.Progress{
			{ItemKind: domain.ItemVocab, ItemKey: words[1].ItemKey(), Wrong: 1},
			{ItemKind: domain.ItemVocab, ItemKey: words[3].ItemKey(), Wrong: 3},
			{ItemKind: domain.ItemVocab, ItemKey: words[4].ItemKey(), Wrong: 1},
		},
		DueRows: []study.Progress{{ItemKey: words[2].ItemKey()}},
	}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), words, nil, missionTopics)
	day := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	got := d.WeakWords(t.Context(), 1, day, map[string]bool{words[4].ItemKey(): true}, 5)
	var keys []string
	for _, target := range got {
		keys = append(keys, target.Key)
	}
	want := []string{words[0].ItemKey(), words[4].ItemKey(), words[1].ItemKey()}
	if !slices.Equal(keys, want) {
		t.Fatalf("WeakWords = %q, want %q", keys, want)
	}
	if limited := d.WeakWords(t.Context(), 1, day, nil, 1); len(limited) != 1 || limited[0].Key != words[0].ItemKey() {
		t.Fatalf("WeakWords with limit 1 = %+v", limited)
	}
	if cold := NewDigester(nil, words, nil, missionTopics).WeakWords(t.Context(), 0, day, nil, 5); len(cold) != 0 {
		t.Fatalf("a learner with no misses got %+v", cold)
	}
}
