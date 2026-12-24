package practice

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// Directions of a ChoiceDrill's cards.
const (
	// ChoicePick shows an item's prompt and asks for its answer.
	ChoicePick = "pick"
	// ChoiceListening plays an item's answer and asks which prompt it belongs
	// to. Only an item learned in ChoicePick starts in it.
	ChoiceListening = "listening"
)

// ChoiceDrill is a multiple-choice drill a study app brings to the server as
// data. The app supplies the questions; the server asks, grades and schedules
// them and lists the drill on its pages.
type ChoiceDrill struct {
	// Kind keys the learners' progress, so it must stay the same once anyone
	// has answered.
	Kind study.ItemKind
	// Title names the drill and Hint says what to do, in Mandarin; the EN ones
	// are for learners who read the interface in English.
	Title   string
	TitleEN string
	Hint    string
	HintEN  string
	// Badge is the character or two that stand for the drill on the home page.
	Badge string
	// ListenHint and ListenHintEN say what to do when an answer is played and
	// its prompt has to be chosen, and turn that on. Leave both empty for a
	// drill whose answers cannot be told apart by ear.
	ListenHint   string
	ListenHintEN string
	// Typed offers learners to type the answer instead of choosing it, for
	// answers with one spelling on their keyboard.
	Typed bool
	Items []ChoiceItem
}

// ChoiceItem is one question, asked with its answer among three of Wrong.
type ChoiceItem struct {
	// Key identifies the item's progress and must stay the same like Kind.
	Key    string
	Prompt string
	Answer string
	// Reading is the answer's pronunciation, such as IPA; empty shows none.
	Reading string
	Wrong   []string
}

// ItemKey returns the key progress is stored under.
func (i ChoiceItem) ItemKey() string { return i.Key }

// Listens reports whether the drill also plays its answers.
func (d ChoiceDrill) Listens() bool { return d.ListenHint != "" }

// Validate reports the first part a learner could not be served with.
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
		if len(options) < optionCount || options[0] == "" || len(slices.Compact(options)) != len(item.Wrong)+1 {
			return fmt.Errorf("choice drill %q: item %q needs %d wrong options or more, all different", d.Kind, item.Key, distractorCount)
		}
	}
	if d.Listens() {
		for _, item := range d.Items {
			if len(d.otherPrompts(item)) < distractorCount {
				return fmt.Errorf("choice drill %q: item %q needs %d items with another prompt and answer to be asked by ear", d.Kind, item.Key, distractorCount)
			}
		}
	}
	return nil
}

// otherPrompts returns the prompts that are wrong when item's answer is
// played. An item with the same answer sounds the same, so its prompt would be
// right too.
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

// ChoicePicker asks the scheduler which item of a ChoiceDrill to quiz next.
func (s *Scheduler) ChoicePicker(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) PickFunc[ChoiceItem] {
	return poolPicker[ChoiceItem](ctx, s, userID, kind, ChoicePick, now)
}

// ChoiceListeningPicker asks the scheduler which item of a ChoiceDrill to play
// next, among those learned from their prompt.
func (s *Scheduler) ChoiceListeningPicker(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) PickFunc[ChoiceItem] {
	return learnedPicker[ChoiceItem](ctx, s, userID, kind, ChoicePick, ChoiceListening, now)
}

// ChoiceOptions returns the item's answer among three of its wrong options,
// in random order.
func ChoiceOptions(item ChoiceItem) []string {
	return choiceAmong(item.Answer, item.Wrong)
}

// ListeningOptions returns the item's prompt among three prompts of the
// drill's other items, in random order.
func (d ChoiceDrill) ListeningOptions(item ChoiceItem) []string {
	return choiceAmong(item.Prompt, d.otherPrompts(item))
}

func choiceAmong(answer string, wrong []string) []string {
	options := make([]string, 0, optionCount)
	for _, i := range rand.Perm(len(wrong))[:distractorCount] {
		options = append(options, wrong[i])
	}
	options = append(options, answer)
	shuffleStrings(options)
	return options
}
