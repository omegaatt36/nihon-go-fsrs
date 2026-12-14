package domain

import (
	"strings"
	"sync"
)

var romajiTables = sync.OnceValue(func() [2]map[string]string {
	hira := make(map[string]string, len(All))
	kata := make(map[string]string, len(All))
	for _, k := range All {
		hira[k.Hiragana] = k.Romaji
		kata[k.Katakana] = k.Romaji
	}
	return [2]map[string]string{hira, kata}
})

// KanaToRomaji converts hiragana and katakana to Hepburn romaji using the
// built-in kana tables. Unmatched runes pass through unchanged.
func KanaToRomaji(kana string) string {
	tables := romajiTables()
	hira, kata := tables[0], tables[1]

	lookup := func(runes []rune) (string, int, bool) {
		if len(runes) >= 2 {
			seq := string(runes[:2])
			if r, ok := hira[seq]; ok {
				return r, 2, true
			}
			if r, ok := kata[seq]; ok {
				return r, 2, true
			}
		}
		seq := string(runes[0])
		if r, ok := hira[seq]; ok {
			return r, 1, true
		}
		if r, ok := kata[seq]; ok {
			return r, 1, true
		}
		return "", 0, false
	}

	runes := []rune(kana)
	var out strings.Builder
	out.Grow(len(kana))
	lastVowel := byte(' ')
	for i := 0; i < len(runes); {
		switch runes[i] {
		case 'っ', 'ッ':
			if i+1 < len(runes) {
				if r, _, ok := lookup(runes[i+1:]); ok && r != "" {
					out.WriteByte(r[0])
				}
			}
			i++
			continue
		case 'ー':
			if lastVowel != ' ' {
				out.WriteByte(lastVowel)
			}
			i++
			continue
		}
		r, n, ok := lookup(runes[i:])
		if !ok {
			// Small foreign-sound kana not modeled in All degrade to vowels or basic forms.
			switch runes[i] {
			case 'ァ', 'ぁ':
				r, n = "a", 1
			case 'ィ', 'ぃ':
				r, n = "i", 1
			case 'ゥ', 'ぅ':
				r, n = "u", 1
			case 'ェ', 'ぇ':
				r, n = "e", 1
			case 'ォ', 'ぉ':
				r, n = "o", 1
			case 'ヴ':
				r, n = "vu", 1
			default:
				out.WriteRune(runes[i])
				i++
				continue
			}
		}
		out.WriteString(r)
		lastVowel = r[len(r)-1]
		i += n
	}
	return out.String()
}
