package jpcourse

import (
	"cmp"
	"strings"
)

type verbClass int

const (
	verbAny verbClass = iota
	verbGodan
	verbIchidan
	verbIrregular
)

var godanDictEnding = map[string]string{
	"い": "う", "き": "く", "ぎ": "ぐ", "し": "す", "ち": "つ",
	"に": "ぬ", "び": "ぶ", "み": "む", "り": "る",
}

// MatchCourseWord is MatchCatalogWord for a textbook word: it also tries the
// dictionary form of a ます form, for the verb group in pos. When several entries fit,
// like あげます for 上げる and 揚げる, it takes the one whose gloss shares the most Chinese
// characters with meaning. A tie matches nothing.
func (idx *VocabIndex) MatchCourseWord(word, reading, pos, meaning string) (int, bool) {
	if idx == nil {
		return 0, false
	}
	spellings := CourseSpellings(word, reading)
	for _, sp := range spellings {
		if w, ok := idx.matchCourseForm(sp[0], sp[1], pos, idx.MatchCatalogWord); ok {
			return w, true
		}
	}
	if meaning == "" {
		return 0, false
	}
	byMeaning := func(word, reading string) (int, bool) { return idx.matchByMeaning(word, reading, meaning) }
	for _, sp := range spellings {
		if w, ok := idx.matchCourseForm(sp[0], sp[1], pos, byMeaning); ok {
			return w, true
		}
	}
	return 0, false
}

// CourseSpellings splits textbook notation into pairs of spelling and reading: きれい（な）
// loses its bracket and いい／よい gives two pairs.
func CourseSpellings(word, reading string) [][2]string {
	words := courseAlternatives(word)
	readings := courseAlternatives(reading)
	var pairs [][2]string
	switch {
	case len(words) == len(readings):
		for i := range words {
			pairs = append(pairs, [2]string{words[i], readings[i]})
		}
	case len(readings) == 1:
		for _, w := range words {
			pairs = append(pairs, [2]string{w, readings[0]})
		}
	case len(words) == 1:
		for _, r := range readings {
			pairs = append(pairs, [2]string{words[0], r})
		}
	default:
		for _, w := range words {
			pairs = append(pairs, [2]string{w, ""})
		}
	}
	return pairs
}

func courseAlternatives(s string) []string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '（', '(':
			depth++
		case '）', ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	var out []string
	for part := range strings.FieldsFuncSeq(b.String(), func(r rune) bool { return r == '／' || r == '/' }) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func (idx *VocabIndex) matchCourseForm(word, reading, pos string, match func(word, reading string) (int, bool)) (int, bool) {
	if w, ok := match(word, reading); ok {
		return w, true
	}
	written := strings.TrimSpace(word)
	kana := strings.TrimSpace(reading)
	if !strings.HasSuffix(written, "ます") && !strings.HasSuffix(kana, "ます") {
		return 0, false
	}
	if dict, ok := honorificDictionaryForm(cmp.Or(kana, written)); ok {
		return match(dict, dict)
	}
	class := verbClassOf(pos)
	writtenForms := dictionaryForms(written, class)
	kanaForms := dictionaryForms(kana, class)

	var found []int
	seen := map[[2]string]bool{}
	for i := range max(len(writtenForms), len(kanaForms)) {
		w, ok := match(formAt(writtenForms, i), formAt(kanaForms, i))
		if !ok {
			continue
		}
		entry := idx.words[w]
		key := [2]string{entry.Kanji, entry.Kana}
		if seen[key] {
			continue
		}
		seen[key] = true
		found = append(found, w)
	}
	if len(found) == 1 {
		return found[0], true
	}
	return 0, false
}

func honorificDictionaryForm(masuKana string) (string, bool) {
	for key, masu := range godanIrregularMasu {
		if masu == masuKana {
			_, kana, _ := strings.Cut(key, "\t")
			return kana, true
		}
	}
	return "", false
}

func formAt(forms []string, i int) string {
	if i < len(forms) {
		return forms[i]
	}
	return ""
}

func verbClassOf(pos string) verbClass {
	pos = strings.ReplaceAll(pos, "Ⅰ", "I")
	pos = strings.ReplaceAll(pos, "Ⅱ", "II")
	pos = strings.ReplaceAll(pos, "Ⅲ", "III")
	switch {
	case strings.Contains(pos, "動詞III"):
		return verbIrregular
	case strings.Contains(pos, "動詞II"):
		return verbIchidan
	case strings.Contains(pos, "動詞I"):
		return verbGodan
	}
	return verbAny
}

func dictionaryForms(masu string, class verbClass) []string {
	stem, ok := strings.CutSuffix(masu, "ます")
	if !ok || stem == "" {
		return nil
	}
	forms := make([]string, 5)
	if class == verbAny || class == verbGodan {
		for from, to := range godanDictEnding {
			if rest, ok := strings.CutSuffix(stem, from); ok && rest != "" {
				forms[0] = rest + to
			}
		}
	}
	if class == verbAny || class == verbIchidan {
		forms[1] = stem + "る"
	}
	if class == verbAny || class == verbIrregular {
		if rest, ok := strings.CutSuffix(stem, "し"); ok {
			forms[2] = rest + "する"
			if class == verbIrregular && rest != "" {
				forms[4] = rest
			}
		}
		switch {
		case stem == "来" || stem == "き":
			forms[3] = map[string]string{"来": "来る", "き": "くる"}[stem]
		case strings.HasSuffix(stem, "来"):
			forms[3] = stem + "る"
		case strings.HasSuffix(stem, "てき"):
			forms[3] = strings.TrimSuffix(stem, "き") + "くる"
		}
	}
	return forms
}

var godanIrregularMasu = map[string]string{
	"なさる\tなさる":       "なさいます",
	"下さる\tくださる":      "くださいます",
	"くださる\tくださる":     "くださいます",
	"いらっしゃる\tいらっしゃる": "いらっしゃいます",
	"おっしゃる\tおっしゃる":   "おっしゃいます",
	"ござる\tござる":       "ございます",
}

func IrregularMasu(key string) (string, bool) { v, ok := godanIrregularMasu[key]; return v, ok }
