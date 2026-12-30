package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
)

func CheckLiveCorrections(cs []learner.Correction, turns []live.Turn) []learner.Correction {
	return live.CheckCorrections(cs, turns, spokenJapanese)
}

func CheckLiveAttempt(it live.ReviewItem, turns []live.Turn, w Word) live.ReviewItem {
	var answers func(quote string) bool
	if it.Direction == string(WordMeaningReading) {
		answers = func(quote string) bool { return containsWord(quote, w) }
	}
	return live.CheckAttempt(it, turns, spokenJapanese, answers)
}

func containsWord(quote string, w Word) bool {
	for _, form := range []string{w.Kanji, w.Kana} {
		form = spokenJapanese(form)
		if form == "" {
			continue
		}
		if strings.Contains(quote, form) {
			return true
		}
		if stem := []rune(form); len(stem) >= 3 && strings.Contains(quote, string(stem[:len(stem)-1])) {
			return true
		}
	}
	return false
}

func spokenJapanese(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 0x60
		}
		return r
	}, live.PlainSpeech(s))
}
