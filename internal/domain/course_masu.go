package domain

import (
	"cmp"
	"strings"
)

// verbClass is the conjugation group a textbook names for a verb.
type verbClass int

const (
	verbAny verbClass = iota
	verbGodan
	verbIchidan
	verbIrregular
)

// godanDictEnding maps the い-row kana a godan ます-stem ends in to the
// う-row kana its dictionary form ends in.
var godanDictEnding = map[string]string{
	"い": "う", "き": "く", "ぎ": "ぐ", "し": "す", "ち": "つ",
	"に": "ぬ", "び": "ぶ", "み": "む", "り": "る",
}

// MatchCourseWord is MatchCatalogWord for a textbook word with its part of
// speech. Textbooks list verbs in their ます form (教えます), while the
// vocabulary list holds dictionary forms (教える), so a ます-form word that
// does not match as written is tried in each dictionary form its conjugation
// group allows. It matches only when exactly one of those forms is in the list.
// Textbook notation is read first: a bracketed part is dropped (きれい（な）)
// and slash-separated spellings (いい／よい) are tried in order. A word that
// fits several entries is settled by its gloss (see matchByMeaning).
func (idx *VocabIndex) MatchCourseWord(word, reading, pos, meaning string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	spellings := courseSpellings(word, reading)
	for _, sp := range spellings {
		if w, ok := matchCourseForm(sp[0], sp[1], pos, idx.MatchCatalogWord); ok {
			return w, true
		}
	}
	if meaning == "" {
		return Word{}, false
	}
	byMeaning := func(word, reading string) (Word, bool) { return idx.matchByMeaning(word, reading, meaning) }
	for _, sp := range spellings {
		if w, ok := matchCourseForm(sp[0], sp[1], pos, byMeaning); ok {
			return w, true
		}
	}
	return Word{}, false
}

// courseSpellings splits a textbook entry into the (written, reading) pairs
// it stands for. Alternatives pair up by position when both fields list the
// same number; a single reading or spelling goes with every alternative of
// the other field.
func courseSpellings(word, reading string) [][2]string {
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

// courseAlternatives drops bracketed notes and splits on slashes.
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

func matchCourseForm(word, reading, pos string, match func(word, reading string) (Word, bool)) (Word, bool) {
	if w, ok := match(word, reading); ok {
		return w, true
	}
	written := strings.TrimSpace(word)
	kana := strings.TrimSpace(reading)
	if !strings.HasSuffix(written, "ます") && !strings.HasSuffix(kana, "ます") {
		return Word{}, false
	}
	if dict, ok := honorificDictionaryForm(cmp.Or(kana, written)); ok {
		return match(dict, dict)
	}
	class := verbClassOf(pos)
	writtenForms := dictionaryForms(written, class)
	kanaForms := dictionaryForms(kana, class)

	var found []Word
	seen := map[string]bool{}
	for i := range max(len(writtenForms), len(kanaForms)) {
		w, ok := match(formAt(writtenForms, i), formAt(kanaForms, i))
		if !ok || seen[w.ItemKey()] {
			continue
		}
		seen[w.ItemKey()] = true
		found = append(found, w)
	}
	if len(found) == 1 {
		return found[0], true
	}
	return Word{}, false
}

// honorificDictionaryForm reverses godanIrregularMasu: いらっしゃいます comes
// from いらっしゃる, which the regular row swap would read as いらっしゃう.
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

// verbClassOf reads a textbook's part-of-speech label. 動詞I is godan, 動詞II
// ichidan and 動詞III する or 来る; marks after the group, like 他動詞 or *,
// are ignored. Anything else allows every group.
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

// dictionaryForms lists the dictionary forms a ます form can come from, in a
// fixed order of groups so the written form and the kana line up: godan,
// ichidan, する, 来る, and for a verb marked 動詞III the noun before します
// (勉強します → 勉強), which is how the vocabulary list holds most する
// verbs. A group that cannot apply yields "" in its place.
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
