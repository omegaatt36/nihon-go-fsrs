package jpquiz

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestGenerateCounterOptions(t *testing.T) {
	for _, item := range domain.CounterItems {
		q, ok, err := GenerateCounter(domain.CounterAllGroups, practice.Focus[domain.CounterItem](item.ItemKey()))
		if err != nil || !ok {
			t.Fatalf("GenerateCounter(%q) found nothing", item.Written)
		}
		if q.Prompt != item.Written || q.Answer != item.Readings[0] {
			t.Errorf("%q: prompt %q answer %q", item.Written, q.Prompt, q.Answer)
		}
		if len(q.Options) != practice.OptionCount || !slices.Contains(q.Options, q.Answer) {
			t.Fatalf("%q: options %v, want %d including %q", item.Written, q.Options, practice.OptionCount, q.Answer)
		}
		seen := map[string]bool{}
		for _, o := range q.Options {
			if seen[o] {
				t.Errorf("%q: duplicate option %q in %v", item.Written, o, q.Options)
			}
			seen[o] = true
			if o != q.Answer && item.Accepts(o) {
				t.Errorf("%q: distractor %q is also a right reading", item.Written, o)
			}
		}
	}
}

func TestGenerateCounterPick(t *testing.T) {
	if _, ok, err := GenerateCounter(domain.CounterAllGroups, practice.Focus[domain.CounterItem]("no such item")); ok || err != nil {
		t.Error("an unknown focus key should find nothing")
	}
	if _, ok, err := GenerateCounter(domain.CounterAllGroups, nil); ok || err != nil {
		t.Error("a nil picker should find nothing")
	}
	if _, ok, err := GenerateCounter(domain.CounterNumbers, practice.Focus[domain.CounterItem]("3本")); ok || err != nil {
		t.Error("the numbers group should not hold 3本")
	}
	for _, c := range CounterPool(domain.CounterTime) {
		if c.Group != domain.CounterTime {
			t.Errorf("time pool holds %q of group %q", c.Written, c.Group)
		}
	}
	if len(CounterPoolKeys(domain.CounterAllGroups)) != len(domain.CounterItems) {
		t.Error("the all pool should hold every item")
	}
}

func TestSoundVariants(t *testing.T) {
	got := soundVariants("さんびゃく")
	for _, want := range []string{"さんひゃく", "さんぴゃく"} {
		if !slices.Contains(got, want) {
			t.Errorf("soundVariants(さんびゃく) = %v, want %q", got, want)
		}
	}
	for _, bad := range []string{"さんびゃきゅう", "じゅうよんん", "じゅうしん", "よちがつ"} {
		for _, reading := range []string{"さんびゃく", "じゅうよん", "しちがつ"} {
			if slices.Contains(soundVariants(reading), bad) {
				t.Errorf("soundVariants(%s) made %q", reading, bad)
			}
		}
	}
	if slices.Contains(soundVariants("じゅうご"), "じゅっご") {
		t.Error("a small っ should only come before k, s, t or p sounds")
	}
}
