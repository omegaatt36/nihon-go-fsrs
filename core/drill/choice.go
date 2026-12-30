package drill

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	// ChoicePick is the direction that shows the prompt and asks for the answer.
	ChoicePick = "pick"
	// ChoiceListening is the direction that plays the answer and asks for the prompt.
	ChoiceListening = "listening"
)

// ChoiceDrill is a multiple-choice drill written as data. Kind and the keys of Items
// name stored progress, so keep them once anyone has answered. ListenHint turns on
// listening, and Typed lets the learner type the answer.
type ChoiceDrill struct {
	Kind         study.ItemKind
	Title        string
	TitleEN      string
	Hint         string
	HintEN       string
	Badge        string
	ListenHint   string
	ListenHintEN string
	Typed        bool
	Items        []ChoiceItem
}

// ChoiceItem is one question: a prompt in the learner's language and its answer in the
// one being learned, with at least DistractorCount wrong answers.
type ChoiceItem struct {
	Key     string
	Prompt  string
	Answer  string
	Reading string
	Wrong   []string
}

// ItemKey returns Key.
func (i ChoiceItem) ItemKey() string { return i.Key }

// Listens reports whether the drill also asks by ear.
func (d ChoiceDrill) Listens() bool { return d.ListenHint != "" }

// Validate says what an incomplete drill is missing.
func (d ChoiceDrill) Validate() error {
	if d.Kind == "" {
		return errors.New("choice drill without a kind")
	}
	if d.Title == "" || d.TitleEN == "" || d.Hint == "" || d.HintEN == "" || d.Badge == "" {
		return fmt.Errorf("choice drill %q needs a title and a hint in both languages and a badge", d.Kind)
	}
	if (d.ListenHint == "") != (d.ListenHintEN == "") {
		return fmt.Errorf("choice drill %q needs its listening hint in both languages", d.Kind)
	}
	if len(d.Items) == 0 {
		return fmt.Errorf("choice drill %q has no items", d.Kind)
	}
	keys := make(map[string]bool, len(d.Items))
	for _, item := range d.Items {
		if item.Key == "" || item.Prompt == "" || item.Answer == "" {
			return fmt.Errorf("choice drill %q: item %q needs a key, a prompt and an answer", d.Kind, item.Key)
		}
		if keys[item.Key] {
			return fmt.Errorf("choice drill %q: item %q is listed twice", d.Kind, item.Key)
		}
		keys[item.Key] = true
		options := slices.Sorted(slices.Values(append([]string{item.Answer}, item.Wrong...)))
		if len(options) < OptionCount || options[0] == "" || len(slices.Compact(options)) != len(item.Wrong)+1 {
			return fmt.Errorf("choice drill %q: item %q needs %d wrong options or more, all different", d.Kind, item.Key, DistractorCount)
		}
	}
	if d.Listens() {
		for _, item := range d.Items {
			if len(d.otherPrompts(item)) < DistractorCount {
				return fmt.Errorf("choice drill %q: item %q needs %d items with another prompt and answer to be asked by ear", d.Kind, item.Key, DistractorCount)
			}
		}
	}
	return nil
}

func (d ChoiceDrill) otherPrompts(item ChoiceItem) []string {
	same := map[string]bool{item.Prompt: true}
	for _, other := range d.Items {
		if other.Answer == item.Answer {
			same[other.Prompt] = true
		}
	}
	var prompts []string
	for _, other := range d.Items {
		if !same[other.Prompt] {
			same[other.Prompt] = true
			prompts = append(prompts, other.Prompt)
		}
	}
	return prompts
}

// ChoicePicker picks an item to ask by its prompt.
func ChoicePicker(ctx context.Context, s Scheduler, userID int64, kind study.ItemKind, now time.Time) PickFunc[ChoiceItem] {
	return PoolPicker[ChoiceItem](ctx, s, userID, kind, ChoicePick, now)
}

// ChoiceListeningPicker picks an item to ask by ear, once it is learned by its prompt.
func ChoiceListeningPicker(ctx context.Context, s Progress, userID int64, kind study.ItemKind, now time.Time) PickFunc[ChoiceItem] {
	return LearnedPicker[ChoiceItem](ctx, s, userID, kind, ChoicePick, ChoiceListening, now)
}

// ChoiceOptions returns the answer among wrong ones, shuffled.
func ChoiceOptions(item ChoiceItem) []string {
	return choiceAmong(item.Answer, item.Wrong)
}

// ListeningOptions returns the prompt among those of items with another answer, shuffled.
func (d ChoiceDrill) ListeningOptions(item ChoiceItem) []string {
	return choiceAmong(item.Prompt, d.otherPrompts(item))
}

func choiceAmong(answer string, wrong []string) []string {
	options := make([]string, 0, OptionCount)
	for _, i := range rand.Perm(len(wrong))[:DistractorCount] {
		options = append(options, wrong[i])
	}
	options = append(options, answer)
	ShuffleOptions(options)
	return options
}
