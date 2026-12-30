package practice

import (
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice/practicetest"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

var missionTopics = map[string]MissionTopic{
	"convenience_store": {Words: "弁当 袋 水", Pattern: "〜てもいいですか"},
	"directions":        {Words: "駅 右", Pattern: "〜はどこですか"},
}

func missionOptions(words ...Word) DigestOptions {
	return DigestOptions{
		Words: words, WordKind: "vocab", WordDirections: []string{"kanji_to_reading"}, Topics: missionTopics,
		Scenes: []string{"cafe", "convenience_store", "directions", "self_intro", "weekend_plans", "shopping", "train"},
	}
}

func TestPersonalMissions(t *testing.T) {
	words := []Word{word("袋", "ふくろ", ""), word("水", "みず", ""), word("弁当", "べんとう", "")}
	repo := &practicetest.StubProgressRepository{Marks: map[string]string{words[0].Key: study.MarkWeak, words[1].Key: study.MarkKnown}, DueRows: []study.Progress{{ItemKey: words[2].Key}}}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), missionOptions(words...))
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
			if target.Key == words[1].Key {
				t.Fatal("known word recommended")
			}
		}
	}
}

func TestColdMissionRotation(t *testing.T) {
	d := NewDigester(nil, missionOptions())
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := d.Missions(t.Context(), 0, day)
	b := d.Missions(t.Context(), 0, day.AddDate(0, 0, 1))
	if len(a) != 7 || a[0].ID == b[0].ID || len(a[0].Targets) != 0 {
		t.Fatalf("bad rotation: %+v", a)
	}
}

func TestMissionsPreferTextbookWords(t *testing.T) {
	words := []Word{word("袋", "ふくろ", ""), word("駅", "えき", ""), word("右", "みぎ", "")}
	repo := &practicetest.StubProgressRepository{Marks: map[string]string{words[0].Key: study.MarkWeak}}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), missionOptions(words...))
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if plans := d.Missions(t.Context(), 1, day); plans[0].ID != "convenience_store" {
		t.Fatalf("without a book, top = %s, want the weak word's scene", plans[0].ID)
	}
	inBook := map[string]bool{words[1].Key: true, words[2].Key: true}
	plans := d.MissionsFor(t.Context(), 1, day, inBook)
	if top := plans[0]; top.ID != "directions" || len(top.Targets) != 2 {
		t.Fatalf("with a book, top = %+v, want directions with both book words", top)
	}
}

func TestWeakWordsTakesWeakAndMissedWordsOfAnyTopic(t *testing.T) {
	words := []Word{word("傘", "かさ", ""), word("猫", "ねこ", ""), word("犬", "いぬ", ""), word("本", "ほん", ""), word("鳥", "とり", "")}
	repo := &practicetest.StubProgressRepository{
		Marks: map[string]string{words[0].Key: study.MarkWeak, words[3].Key: study.MarkKnown},
		Touched: []study.Progress{
			{ItemKind: "vocab", ItemKey: words[1].Key, Wrong: 1},
			{ItemKind: "vocab", ItemKey: words[3].Key, Wrong: 3},
			{ItemKind: "vocab", ItemKey: words[4].Key, Wrong: 1},
		},
		DueRows: []study.Progress{{ItemKey: words[2].Key}},
	}
	d := NewDigester(NewScheduler(repo, drill.CoursePolicy()), missionOptions(words...))
	day := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	got := d.WeakWords(t.Context(), 1, day, map[string]bool{words[4].Key: true}, 5)
	var keys []string
	for _, target := range got {
		keys = append(keys, target.Key)
	}
	want := []string{words[0].Key, words[4].Key, words[1].Key}
	if !slices.Equal(keys, want) {
		t.Fatalf("WeakWords = %q, want %q", keys, want)
	}
	if limited := d.WeakWords(t.Context(), 1, day, nil, 1); len(limited) != 1 || limited[0].Key != words[0].Key {
		t.Fatalf("WeakWords with limit 1 = %+v", limited)
	}
	if cold := NewDigester(nil, missionOptions(words...)).WeakWords(t.Context(), 0, day, nil, 5); len(cold) != 0 {
		t.Fatalf("a learner with no misses got %+v", cold)
	}
}
