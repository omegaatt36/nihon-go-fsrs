package domain

import (
	"strings"
	"unicode"
)

// PronounceMark is one kana of the expected reading, or one extra kana that
// was heard, with how it compares.
type PronounceMark struct {
	Text string
	// Status is "ok", "wrong" (heard as Heard), "missing" or "extra".
	Status string
	Heard  string
}

// PronounceScore compares what a speaker was asked to say with what was heard.
type PronounceScore struct {
	Expected string
	Heard    string
	// Score is the share of expected kana that were heard, 0 to 100.
	Score int
	Marks []PronounceMark
}

// NormalizeKana turns text into the plain hiragana it sounds like: katakana
// becomes hiragana, a long-vowel mark becomes the vowel it stretches, を becomes
// お, and anything that is not kana (punctuation, spaces) is dropped. It
// reports false when text holds a letter that is not kana, such as a kanji,
// a digit or a Latin letter, since its sound is unknown.
func NormalizeKana(text string) (string, bool) {
	var out []rune
	ok := true
	for _, c := range text {
		switch {
		case c >= 'ァ' && c <= 'ヶ':
			c -= 0x60
		case c == 'ー' || c == '〜':
			if len(out) == 0 {
				continue
			}
			c = vowelOf(out[len(out)-1])
			if c == 0 {
				continue
			}
		case unicode.Is(unicode.Hiragana, c):
		case unicode.IsLetter(c) || unicode.IsDigit(c):
			ok = false
			continue
		default:
			continue
		}
		if c == 'を' {
			c = 'お'
		}
		out = append(out, c)
	}
	return string(out), ok
}

var kanaRows = map[rune]string{
	'あ': "あかさたなはまやらわがざだばぱぁゃゎ",
	'い': "いきしちにひみりぎじぢびぴぃ",
	'う': "うくすつぬふむゆるぐずづぶぷぅゅっ",
	'え': "えけせてねへめれげぜでべぺぇ",
	'お': "おこそとのほもよろをごぞどぼぽぉょ",
}

// vowelOf returns the vowel kana that lengthens c, or 0 for ん and other marks.
func vowelOf(c rune) rune {
	for vowel, row := range kanaRows {
		if strings.ContainsRune(row, c) {
			return vowel
		}
	}
	return 0
}

// sameSound reports whether heard kana h stands for expected kana e, given the
// expected kana before it. Particles は and へ sound like わ and え, and a long
// e or o is often written with い or う.
func sameSound(e, h, before rune) bool {
	if e == h {
		return true
	}
	switch [2]rune{e, h} {
	case [2]rune{'は', 'わ'}, [2]rune{'わ', 'は'}, [2]rune{'へ', 'え'}, [2]rune{'え', 'へ'}:
		return true
	case [2]rune{'い', 'え'}, [2]rune{'え', 'い'}:
		return vowelOf(before) == 'え'
	case [2]rune{'う', 'お'}, [2]rune{'お', 'う'}:
		return vowelOf(before) == 'お'
	}
	return false
}

// ScorePronunciation aligns the heard kana to the expected kana by edit
// distance and scores the share of expected kana heard right.
func ScorePronunciation(expected, heard string) PronounceScore {
	want, _ := NormalizeKana(expected)
	got, _ := NormalizeKana(heard)
	e, h := []rune(want), []rune(got)
	// cost[i][j] is the edit distance between e[i:] and h[j:].
	cost := make([][]int, len(e)+1)
	for i := range cost {
		cost[i] = make([]int, len(h)+1)
	}
	for i := len(e); i >= 0; i-- {
		for j := len(h); j >= 0; j-- {
			switch {
			case i == len(e):
				cost[i][j] = len(h) - j
			case j == len(h):
				cost[i][j] = len(e) - i
			default:
				sub := cost[i+1][j+1]
				if !sameSound(e[i], h[j], before(e, i)) {
					sub++
				}
				cost[i][j] = min(sub, cost[i+1][j]+1, cost[i][j+1]+1)
			}
		}
	}
	score := PronounceScore{Expected: want, Heard: got}
	right := 0
	for i, j := 0, 0; i < len(e) || j < len(h); {
		switch {
		case i < len(e) && j < len(h) && sameSound(e[i], h[j], before(e, i)) && cost[i][j] == cost[i+1][j+1]:
			score.Marks = append(score.Marks, PronounceMark{Text: string(e[i]), Status: "ok"})
			right++
			i, j = i+1, j+1
		case i < len(e) && j < len(h) && cost[i][j] == cost[i+1][j+1]+1:
			score.Marks = append(score.Marks, PronounceMark{Text: string(e[i]), Status: "wrong", Heard: string(h[j])})
			i, j = i+1, j+1
		case i < len(e) && cost[i][j] == cost[i+1][j]+1:
			score.Marks = append(score.Marks, PronounceMark{Text: string(e[i]), Status: "missing"})
			i++
		default:
			score.Marks = append(score.Marks, PronounceMark{Text: string(h[j]), Status: "extra"})
			j++
		}
	}
	if len(e) > 0 {
		// Extra sounds count against the score too, so a long ramble never scores full.
		extra := len(score.Marks) - len(e)
		score.Score = max(0, (right-extra)*100/len(e))
	}
	return score
}

func before(e []rune, i int) rune {
	if i == 0 {
		return 0
	}
	return e[i-1]
}
