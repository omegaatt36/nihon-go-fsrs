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

const (
	ChoicePick      = "pick"
	ChoiceListening = "listening"
)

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

type ChoiceItem struct {
	Key     string
	Prompt  string
	Answer  string
	Reading string
	Wrong   []string
}

func (i ChoiceItem) ItemKey() string { return i.Key }

func (d ChoiceDrill) Listens() bool { return d.ListenHint != "" }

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

func (s *Scheduler) ChoicePicker(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) PickFunc[ChoiceItem] {
	return poolPicker[ChoiceItem](ctx, s, userID, kind, ChoicePick, now)
}

func (s *Scheduler) ChoiceListeningPicker(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) PickFunc[ChoiceItem] {
	return learnedPicker[ChoiceItem](ctx, s, userID, kind, ChoicePick, ChoiceListening, now)
}

func ChoiceOptions(item ChoiceItem) []string {
	return choiceAmong(item.Answer, item.Wrong)
}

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
