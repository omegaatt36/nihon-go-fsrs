package domain

import (
	"slices"
	"testing"
)

func TestNumberReadings(t *testing.T) {
	cases := map[int][]string{
		4:     {"よん"},
		14:    {"じゅうよん", "じゅうし"},
		17:    {"じゅうなな", "じゅうしち"},
		40:    {"よんじゅう"},
		300:   {"さんびゃく"},
		600:   {"ろっぴゃく"},
		800:   {"はっぴゃく"},
		3000:  {"さんぜん"},
		8000:  {"はっせん"},
		10000: {"いちまん"},
		365:   {"さんびゃくろくじゅうご"},
		75000: {"ななまんごせん"},
	}
	for n, want := range cases {
		if got := NumberReadings(n); !slices.Equal(got, want) {
			t.Errorf("NumberReadings(%d) = %v, want %v", n, got, want)
		}
	}
	if got := NumberReadings(0); got != nil {
		t.Errorf("NumberReadings(0) = %v, want nil", got)
	}
}

func TestCounterItems(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range CounterItems {
		if seen[c.Written] {
			t.Errorf("duplicate item %q", c.Written)
		}
		seen[c.Written] = true
		if len(c.Readings) == 0 || c.Readings[0] == "" {
			t.Errorf("%q has no reading", c.Written)
		}
		if !c.Group.Valid() || c.Group == CounterAllGroups {
			t.Errorf("%q has group %q", c.Written, c.Group)
		}
		for _, w := range c.Wrong {
			if c.Accepts(w) {
				t.Errorf("%q lists its own reading %q as a mix-up", c.Written, w)
			}
		}
	}
	for written := range counterWrong {
		if !seen[written] {
			t.Errorf("mix-ups for %q, which no item has", written)
		}
	}

	for written, want := range map[string]string{
		"3本": "さんぼん", "6本": "ろっぽん", "1人": "ひとり", "4時": "よじ",
		"9月": "くがつ", "1日": "ついたち", "20日": "はつか", "20歳": "はたち", "何階": "なんがい",
	} {
		c, ok := CounterByKey(written)
		if !ok || c.Readings[0] != want {
			t.Errorf("CounterByKey(%q) = %+v, %v, want reading %q", written, c, ok, want)
		}
	}
	if c, _ := CounterByKey("8本"); !c.Accepts("はちほん") {
		t.Errorf("8本 readings %v, want はちほん accepted too", c.Readings)
	}
	if _, ok := CounterByKey("3本\t"); ok {
		t.Error("CounterByKey found an unknown key")
	}
}

func TestCounterGroupMatches(t *testing.T) {
	if !CounterAllGroups.Matches(CounterTime) || !CounterGroup("bogus").Matches(CounterTime) {
		t.Error("all and unknown groups should match every item")
	}
	if CounterThings.Matches(CounterTime) || !CounterTime.Matches(CounterTime) {
		t.Error("a named group should match only its own items")
	}
}
