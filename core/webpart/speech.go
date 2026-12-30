package webpart

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
)

type Speech struct {
	ToWord           string
	ToMeaning        string
	Label            func(key string) string
	Says             func(line, key string) bool
	Ruby             func(text, reading string) []language.RubySegment
	CheckAttempt     func(it live.ReviewItem, turns []live.Turn) live.ReviewItem
	CheckCorrections func(cs []learner.Correction, turns []live.Turn) []learner.Correction
}

func (s Speech) WithDefaults() Speech {
	if s.Label == nil {
		s.Label = func(key string) string { return key }
	}
	if s.Says == nil {
		s.Says = strings.Contains
	}
	if s.Ruby == nil {
		s.Ruby = func(string, string) []language.RubySegment { return nil }
	}
	if s.CheckAttempt == nil {
		s.CheckAttempt = func(it live.ReviewItem, turns []live.Turn) live.ReviewItem {
			return live.CheckAttempt(it, turns, live.PlainSpeech, nil)
		}
	}
	if s.CheckCorrections == nil {
		s.CheckCorrections = func(cs []learner.Correction, turns []live.Turn) []learner.Correction {
			return live.CheckCorrections(cs, turns, live.PlainSpeech)
		}
	}
	return s
}

type MistakePattern struct {
	Name    string
	Detail  string
	PerKind bool
}
