package webpart

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
)

// Speech is how spoken lines are compared and shown in Live conversations and role-play.
type Speech struct {
	// ToWord is the direction of a card that asks for the word, and ToMeaning of one that asks for
	// its meaning. Without them, they are those of the lesson word drill.
	ToWord    string
	ToMeaning string
	// Label writes a word as a prompt and the pages show it.
	Label func(key string) string
	// Says reports whether a line uses the word.
	Says func(line, key string) bool
	// Ruby puts a reading over a reply of the model.
	Ruby func(text, reading string) []language.RubySegment
	// CheckAttempt checks the model's review of a word against the transcript.
	CheckAttempt func(it live.ReviewItem, turns []live.Turn) live.ReviewItem
	// CheckCorrections keeps the corrections of lines the learner really said.
	CheckCorrections func(cs []learner.Correction, turns []live.Turn) []learner.Correction
}

// WithDefaults compares plain text where the language brings no rule.
func (s Speech) WithDefaults() Speech {
	if s.ToWord == "" && s.ToMeaning == "" {
		s.ToWord, s.ToMeaning = drill.LessonWordRecall, drill.LessonWordListening
	}
	if s.Label == nil {
		s.Label = func(key string) string { return key }
	}
	if s.Says == nil {
		s.Says = func(line, key string) bool { return strings.Contains(live.PlainSpeech(line), live.PlainSpeech(key)) }
	}
	if s.Ruby == nil {
		s.Ruby = func(string, string) []language.RubySegment { return nil }
	}
	if s.CheckAttempt == nil {
		s.CheckAttempt = func(it live.ReviewItem, turns []live.Turn) live.ReviewItem {
			if it.Direction != s.ToWord {
				return live.CheckAttempt(it, turns, live.PlainSpeech, nil)
			}
			return live.CheckAttempt(it, turns, live.PlainSpeech, func(quote string) bool {
				return strings.Contains(quote, live.PlainSpeech(it.Item.Text))
			})
		}
	}
	if s.CheckCorrections == nil {
		s.CheckCorrections = func(cs []learner.Correction, turns []live.Turn) []learner.Correction {
			return live.CheckCorrections(cs, turns, live.PlainSpeech)
		}
	}
	return s
}

// MistakePattern is a slip that can come back.
type MistakePattern struct {
	Name   string
	Detail string
	// PerKind counts it apart for each drill and Detail.
	PerKind bool
}
