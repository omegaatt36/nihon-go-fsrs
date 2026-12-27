package domain

import (
	"strings"
	"unicode/utf8"
)

type MandarinRule string

const (
	MandarinNG       MandarinRule = "ng"
	MandarinN        MandarinRule = "n"
	MandarinEntering MandarinRule = "entering"
)

type MandarinHint struct {
	Rule MandarinRule
	On   []string
}

func (k Kanji) MandarinHints() []MandarinHint {
	final := pinyinFinal(k.Pinyin)
	var ng, n, entering []string
	for _, on := range k.On {
		last, size := utf8.DecodeLastRuneInString(on)
		if size == 0 {
			continue
		}
		switch {
		case strings.HasSuffix(final, "ng") && (last == 'ウ' || last == 'イ'):
			ng = append(ng, on)
		case strings.HasSuffix(final, "n") && !strings.HasSuffix(final, "ng") && last == 'ン':
			n = append(n, on)
		}
		if strings.ContainsRune("クキツチ", last) && len(Morae(on)) > 1 {
			entering = append(entering, on)
		}
	}
	var hints []MandarinHint
	for _, h := range []MandarinHint{{MandarinNG, ng}, {MandarinN, n}, {MandarinEntering, entering}} {
		if len(h.On) > 0 {
			hints = append(hints, h)
		}
	}
	return hints
}

func pinyinFinal(pinyin string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(pinyin), " ")
	var b strings.Builder
	for _, r := range strings.ToLower(first) {
		if plain, ok := pinyinToneless[r]; ok {
			r = plain
		}
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var pinyinToneless = func() map[rune]rune {
	m := make(map[rune]rune)
	for plain, toned := range map[rune]string{'a': "āáǎà", 'e': "ēéěè", 'i': "īíǐì", 'o': "ōóǒò", 'u': "ūúǔù", 'v': "üǖǘǚǜ"} {
		for _, r := range toned {
			m[r] = plain
		}
	}
	return m
}()
