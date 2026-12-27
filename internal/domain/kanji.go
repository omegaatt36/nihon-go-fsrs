package domain

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const ItemKanji study.ItemKind = "kanji"

type KanjiDirection string

const (
	KanjiRead  KanjiDirection = "read"
	KanjiPick  KanjiDirection = "pick"
	KanjiWrite KanjiDirection = "write"
)

var KanjiDirections = []KanjiDirection{KanjiRead, KanjiPick, KanjiWrite}

func (d KanjiDirection) Valid() bool {
	switch d {
	case KanjiRead, KanjiPick, KanjiWrite:
		return true
	default:
		return false
	}
}

func (d KanjiDirection) Default() KanjiDirection {
	if d.Valid() {
		return d
	}
	return KanjiRead
}

func (d KanjiDirection) Label() string {
	switch d {
	case KanjiPick:
		return "意思 → 選漢字"
	case KanjiWrite:
		return "手寫漢字"
	default:
		return "漢字 → 讀音"
	}
}

type Kanji struct {
	Char      string
	On        []string
	Kun       []string
	Meaning   string
	MeaningEN string
	Strokes   int
	Level     JLPTLevel
	Pinyin    string `json:",omitempty"`
}

func (k Kanji) ItemKey() string {
	return k.Char
}

func (k Kanji) Readings() []string {
	out := make([]string, 0, len(k.On)+len(k.Kun))
	seen := make(map[string]bool, cap(out))
	for _, raw := range k.On {
		if r := KanjiReadingDisplay(raw); r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, raw := range k.Kun {
		if r := KanjiReadingDisplay(raw); r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

func (k Kanji) OnReadings() []string {
	return displayReadings(k.On)
}

func (k Kanji) KunReadings() []string {
	return displayReadings(k.Kun)
}

func displayReadings(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		if d := KanjiReadingDisplay(r); d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

func (k Kanji) PrimaryReadings() []string {
	var out []string
	if on := k.OnReadings(); len(on) > 0 {
		out = append(out, on[0])
	}
	if kun := k.KunReadings(); len(kun) > 0 {
		out = append(out, kun[0])
	}
	return out
}

func (k Kanji) Accepts(reading string) bool {
	return reading != "" && slices.Contains(k.Readings(), reading)
}

func (k Kanji) HasReading() bool {
	return len(k.Readings()) > 0
}

func KanjiReadingDisplay(raw string) string {
	r := strings.Trim(strings.TrimSpace(raw), "-")
	stem, okurigana, ok := strings.Cut(r, ".")
	if !ok || okurigana == "" {
		return stem
	}
	return stem + "（" + okurigana + "）"
}

func KanjiReadingSound(display string) string {
	return foldKana(strings.NewReplacer("（", "", "）", "").Replace(display))
}

func KanjiReadingStem(display string) string {
	stem, _, _ := strings.Cut(display, "（")
	return foldKana(stem)
}

func IsKanjiChar(s string) bool {
	r, size := utf8.DecodeRuneInString(s)
	return size > 0 && size == len(s) && isHan(r)
}

func MergeKanji(primary, fallback []Kanji) []Kanji {
	byChar := make(map[string]Kanji, len(fallback))
	for _, k := range fallback {
		byChar[k.Char] = k
	}
	out := make([]Kanji, 0, len(primary)+len(fallback))
	seen := make(map[string]bool, len(primary))
	for _, k := range primary {
		if seen[k.Char] || !IsKanjiChar(k.Char) {
			continue
		}
		seen[k.Char] = true
		if fb, ok := byChar[k.Char]; ok {
			k.Meaning = cmp.Or(k.Meaning, fb.Meaning)
			k.MeaningEN = cmp.Or(k.MeaningEN, fb.MeaningEN)
			k.Level = cmp.Or(k.Level, fb.Level)
			k.Pinyin = cmp.Or(k.Pinyin, fb.Pinyin)
		}
		out = append(out, k)
	}
	for _, k := range fallback {
		if !seen[k.Char] {
			seen[k.Char] = true
			out = append(out, k)
		}
	}
	return out
}

const kanjiExampleLimit = 3

func indexKanjiWords(words []Word) map[string][]Word {
	idx := make(map[string][]Word)
	for _, w := range words {
		if !w.HasKanji() {
			continue
		}
		seen := make(map[rune]bool, utf8.RuneCountInString(w.Kanji))
		for _, r := range w.Kanji {
			if !isHan(r) || seen[r] {
				continue
			}
			seen[r] = true
			idx[string(r)] = append(idx[string(r)], w)
		}
	}
	for char, list := range idx {
		slices.SortStableFunc(list, func(a, b Word) int {
			return cmp.Or(
				cmp.Compare(levelRank(a.Level), levelRank(b.Level)),
				cmp.Compare(utf8.RuneCountInString(a.Kanji), utf8.RuneCountInString(b.Kanji)),
			)
		})
		idx[char] = list[:min(len(list), kanjiExampleLimit)]
	}
	return idx
}

func levelRank(l JLPTLevel) int {
	switch l {
	case LevelN5:
		return 0
	case LevelN4:
		return 1
	case LevelN3:
		return 2
	case LevelN2:
		return 3
	case LevelN1:
		return 4
	default:
		return 5
	}
}
