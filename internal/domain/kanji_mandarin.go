package domain

import (
	"strings"
	"unicode/utf8"
)

// MandarinRule names a regular match between a kanji's Mandarin sound and its
// on'yomi, both borrowed from the same Middle Chinese reading.
type MandarinRule string

const (
	// MandarinNG: a Mandarin -ng final became ウ or イ (東 dōng → トウ, 生 shēng → セイ).
	MandarinNG MandarinRule = "ng"
	// MandarinN: a Mandarin -n final, and the old -m that merged into it,
	// became ン (山 shān → サン, 三 sān → サン).
	MandarinN MandarinRule = "n"
	// MandarinEntering: an old checked-tone syllable kept its stop final as
	// ク, キ, ツ or チ, which Mandarin has lost (学 xué → ガク, 日 rì → ニチ).
	MandarinEntering MandarinRule = "entering"
)

// MandarinHint is one rule that holds for a kanji, with the on'yomi it explains.
type MandarinHint struct {
	Rule MandarinRule
	On   []string
}

// MandarinHints returns the rules that link k's Mandarin reading to its
// on'yomi. A rule is listed only when one of k's own on'yomi follows it, so a
// hint never claims a pattern the kanji breaks. The entering-tone rule needs
// no pinyin, because it is read from the on'yomi alone.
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
		// A one-mora reading such as 気's キ is not a stop final.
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

// pinyinFinal returns the first syllable of pinyin in plain lowercase letters,
// without tone marks or tone numbers: "xué" and "xue2" both give "xue".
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

// pinyinToneless maps each toned pinyin vowel to its plain letter.
var pinyinToneless = func() map[rune]rune {
	m := make(map[rune]rune)
	for plain, toned := range map[rune]string{'a': "āáǎà", 'e': "ēéěè", 'i': "īíǐì", 'o': "ōóǒò", 'u': "ūúǔù", 'v': "üǖǘǚǜ"} {
		for _, r := range toned {
			m[r] = plain
		}
	}
	return m
}()
