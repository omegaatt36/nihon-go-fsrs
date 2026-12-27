package domain

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

type MistakeRecord struct {
	Kind      study.ItemKind
	Key       string
	Direction string
	Expected  string
	Picked    string
	At        time.Time
}

type MistakeStore interface {
	SaveMistake(ctx context.Context, userID int64, requestID string, m MistakeRecord) error
	MistakesSince(ctx context.Context, userID int64, since time.Time) ([]MistakeRecord, error)
}

type ReadingSlip string

const (
	SlipSmallTsu  ReadingSlip = "small_tsu"
	SlipLongVowel ReadingSlip = "long_vowel"
	SlipVoicing   ReadingSlip = "voicing"
	SlipSmallKana ReadingSlip = "small_kana"
)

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
