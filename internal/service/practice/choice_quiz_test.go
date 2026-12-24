package practice

import (
	"slices"
	"strings"
	"testing"
)

func capitalsDrill() ChoiceDrill {
	return ChoiceDrill{
		Kind: "capital", Title: "首都", TitleEN: "Capitals", Hint: "選出首都。", HintEN: "Pick the capital.", Badge: "都",
		Items: []ChoiceItem{
			{Key: "fr", Prompt: "法國", Answer: "Paris", Wrong: []string{"Lyon", "Nice", "Lille", "Nantes"}},
			{Key: "it", Prompt: "義大利", Answer: "Rome", Wrong: []string{"Milan", "Turin", "Naples"}},
		},
	}
}

func TestChoiceDrillValidate(t *testing.T) {
	if err := capitalsDrill().Validate(); err != nil {
		t.Fatalf("complete drill: %v", err)
	}
	for _, tt := range []struct {
		name  string
		spoil func(*ChoiceDrill)
		want  string
	}{
		{"no kind", func(d *ChoiceDrill) { d.Kind = "" }, "without a kind"},
		{"no English title", func(d *ChoiceDrill) { d.TitleEN = "" }, "both languages"},
		{"no items", func(d *ChoiceDrill) { d.Items = nil }, "no items"},
		{"no key", func(d *ChoiceDrill) { d.Items[1].Key = "" }, "needs a key"},
		{"same key twice", func(d *ChoiceDrill) { d.Items[1].Key = "fr" }, "listed twice"},
		{"too few wrong options", func(d *ChoiceDrill) { d.Items[1].Wrong = []string{"Milan", "Turin"} }, "3 wrong options"},
		{"the answer among the wrong options", func(d *ChoiceDrill) { d.Items[1].Wrong[0] = "Rome" }, "all different"},
		{"an empty wrong option", func(d *ChoiceDrill) { d.Items[1].Wrong[0] = "" }, "all different"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := capitalsDrill()
			tt.spoil(&d)
			if err := d.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate() = %v, want an error about %q", err, tt.want)
			}
		})
	}
}

// listeningCapitals plays its answers. Two of its items share one, so neither
// may stand as a wrong option for the other.
func listeningCapitals() ChoiceDrill {
	d := capitalsDrill()
	d.ListenHint, d.ListenHintEN = "聽首都，選出國家。", "Hear the capital and pick the country."
	wrong := []string{"Porto", "Braga", "Faro"}
	d.Items = append(d.Items,
		ChoiceItem{Key: "pt", Prompt: "葡萄牙", Answer: "Lisbon", Wrong: wrong},
		ChoiceItem{Key: "pt-old", Prompt: "葡萄牙王國", Answer: "Lisbon", Wrong: wrong},
		ChoiceItem{Key: "es", Prompt: "西班牙", Answer: "Madrid", Wrong: wrong})
	return d
}

func TestListeningChoiceDrillValidate(t *testing.T) {
	if err := listeningCapitals().Validate(); err != nil {
		t.Fatalf("complete drill: %v", err)
	}
	for _, tt := range []struct {
		name  string
		spoil func(*ChoiceDrill)
		want  string
	}{
		{"a hint in one language", func(d *ChoiceDrill) { d.ListenHintEN = "" }, "both languages"},
		{"too few other prompts", func(d *ChoiceDrill) { d.Items = d.Items[1:] }, "asked by ear"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := listeningCapitals()
			tt.spoil(&d)
			if err := d.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate() = %v, want an error about %q", err, tt.want)
			}
		})
	}
}

func TestListeningOptionsLeaveOutWhatSoundsTheSame(t *testing.T) {
	d := listeningCapitals()
	want := []string{"法國", "義大利", "葡萄牙", "西班牙"}
	slices.Sort(want)
	for range 20 {
		if got := slices.Sorted(slices.Values(d.ListeningOptions(d.Items[2]))); !slices.Equal(got, want) {
			t.Fatalf("options = %v, want %v without the other item answered Lisbon", got, want)
		}
	}
}

func TestChoiceOptions(t *testing.T) {
	item := capitalsDrill().Items[0]
	for range 20 {
		options := ChoiceOptions(item)
		if len(options) != optionCount || !slices.Contains(options, item.Answer) {
			t.Fatalf("options = %v, want four with the answer", options)
		}
		if distinct := slices.Compact(slices.Sorted(slices.Values(options))); len(distinct) != optionCount {
			t.Fatalf("options = %v, want no repeats", options)
		}
	}
	if want := []string{"Lyon", "Nice", "Lille", "Nantes"}; !slices.Equal(item.Wrong, want) {
		t.Errorf("wrong options became %v, want the app's own list untouched", item.Wrong)
	}
}
