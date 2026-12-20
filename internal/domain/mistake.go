package domain

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// MistakeRecord is one wrong first answer, kept so recurring mistakes can be
// coached. Expected is the answer the drill wanted and Picked what the
// learner chose or typed.
type MistakeRecord struct {
	Kind      study.ItemKind
	Key       string
	Direction string
	Expected  string
	Picked    string
	At        time.Time
}

// MistakeStore keeps each learner's recent wrong answers.
type MistakeStore interface {
	// SaveMistake records m for userID. A request ID saved before is
	// ignored, so an answer sent again after a lost response counts once.
	SaveMistake(ctx context.Context, userID int64, requestID string, m MistakeRecord) error
	// MistakesSince lists userID's mistakes at or after since, newest first.
	MistakesSince(ctx context.Context, userID int64, since time.Time) ([]MistakeRecord, error)
}

// ReadingSlip is a kind of mistake in writing a reading in kana.
type ReadingSlip string

const (
	// SlipSmallTsu adds or drops a small っ, as in きて for きって.
	SlipSmallTsu ReadingSlip = "small_tsu"
	// SlipLongVowel adds or drops a long vowel, as in おばさん for おばあさん.
	SlipLongVowel ReadingSlip = "long_vowel"
	// SlipVoicing adds or drops the voicing marks, as in さんほん for さんぼん.
	SlipVoicing ReadingSlip = "voicing"
	// SlipSmallKana writes a small kana full size or the reverse, as in きよう for きょう.
	SlipSmallKana ReadingSlip = "small_kana"
)

// ReadingSlipOf names the one slip that turns expected into picked, when both
// are readings in kana and they differ by exactly that kind of slip.
// Katakana and hiragana compare equal.
func ReadingSlipOf(expected, picked string) (ReadingSlip, bool) {
	e, p := foldKana(strings.TrimSpace(expected)), foldKana(strings.TrimSpace(picked))
	if e == p || !readingKana(e) || !readingKana(p) {
		return "", false
	}
	for _, slip := range []struct {
		kind ReadingSlip
		fold func(string) string
	}{
		{SlipSmallTsu, func(s string) string { return strings.ReplaceAll(s, "っ", "") }},
		{SlipLongVowel, shortenVowels},
		{SlipVoicing, unvoice},
		{SlipSmallKana, enlargeSmallKana},
	} {
		if slip.fold(e) == slip.fold(p) {
			return slip.kind, true
		}
	}
	return "", false
}

func readingKana(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.Is(unicode.Hiragana, r) && r != 'ー' {
			return false
		}
	}
	return true
}

// kanaVowels gives each hiragana's vowel, so a following あいうえお can be
// read as lengthening it.
var kanaVowels = func() map[rune]rune {
	rows := map[rune]string{
		'あ': "あかさたなはまやらわがざだばぱゃぁ",
		'い': "いきしちにひみりぎじぢびぴぃ",
		'う': "うくすつぬふむゆるぐずづぶぷゅぅ",
		'え': "えけせてねへめれげぜでべぺぇ",
		'お': "おこそとのほもよろをごぞどぼぽょぉ",
	}
	out := map[rune]rune{}
	for vowel, kana := range rows {
		for _, r := range kana {
			out[r] = vowel
		}
	}
	return out
}()

// shortenVowels drops ー and each vowel that only lengthens the one before
// it: ああ, いい, うう, えい or ええ, おう or おお.
func shortenVowels(s string) string {
	var b strings.Builder
	var prev rune
	for _, r := range s {
		if r == 'ー' {
			continue
		}
		v := kanaVowels[prev]
		if prev != 0 && (r == v || (v == 'え' && r == 'い') || (v == 'お' && r == 'う')) {
			continue
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

// unvoice maps が to か, ば and ぱ to は, and so on.
func unvoice(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 'ゔ':
			return 'う'
		case strings.ContainsRune("がぎぐげござじずぜぞだぢづでどばびぶべぼ", r):
			return r - 1
		case strings.ContainsRune("ぱぴぷぺぽ", r):
			return r - 2
		}
		return r
	}, s)
}

func enlargeSmallKana(s string) string {
	return strings.NewReplacer("ゃ", "や", "ゅ", "ゆ", "ょ", "よ", "ぁ", "あ", "ぃ", "い", "ぅ", "う", "ぇ", "え", "ぉ", "お", "ゎ", "わ").Replace(s)
}
