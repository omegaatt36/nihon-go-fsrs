package domain

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemKanji tracks the single-kanji drill, keyed by the character, with one
// memory state per KanjiDirection.
const ItemKanji study.ItemKind = "kanji"

// KanjiDirection selects which way a kanji question runs.
type KanjiDirection string

const (
	// KanjiRead shows the kanji and asks for one of its readings.
	KanjiRead KanjiDirection = "read"
	// KanjiPick shows the meaning and readings and asks to pick the kanji.
	KanjiPick KanjiDirection = "pick"
	// KanjiWrite shows the meaning and readings and asks the learner to write
	// the kanji by hand, then grade themselves against the standard glyph.
	KanjiWrite KanjiDirection = "write"
)

// KanjiDirections lists the directions in teaching order.
var KanjiDirections = []KanjiDirection{KanjiRead, KanjiPick, KanjiWrite}

// Valid reports whether d is a supported KanjiDirection.
func (d KanjiDirection) Valid() bool {
	switch d {
	case KanjiRead, KanjiPick, KanjiWrite:
		return true
	default:
		return false
	}
}

// Default returns d when valid, KanjiRead otherwise.
func (d KanjiDirection) Default() KanjiDirection {
	if d.Valid() {
		return d
	}
	return KanjiRead
}

// Label is the direction's learner-facing name.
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

// Kanji is one character with its readings, following KANJIDIC2's notation:
// on readings in katakana; kun readings in hiragana, where "." marks the start
// of the okurigana (た.べる) and a leading or trailing "-" marks a prefix or
// suffix use.
type Kanji struct {
	Char string
	On   []string
	Kun  []string
	// Meaning is the Traditional Chinese gloss; MeaningEN the English one.
	// Either may be empty, and the UI falls back to the other.
	Meaning   string
	MeaningEN string
	Strokes   int
	Level     JLPTLevel
	// Pinyin is the Mandarin reading in Hanyu Pinyin, with tone marks or tone
	// numbers, for hints that link the Chinese sound to the on'yomi. Optional.
	Pinyin string `json:",omitempty"`
}

// ItemKey returns the progress key: the character itself.
func (k Kanji) ItemKey() string {
	return k.Char
}

// Readings returns every reading in display form, on readings first.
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

// OnReadings returns the on readings in display form.
func (k Kanji) OnReadings() []string {
	return displayReadings(k.On)
}

// KunReadings returns the kun readings in display form.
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

// PrimaryReadings returns the readings a question may ask for: the first on
// reading and the first kun reading, since data sources list the common ones first.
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

// Accepts reports whether reading is one of k's readings in display form.
func (k Kanji) Accepts(reading string) bool {
	return reading != "" && slices.Contains(k.Readings(), reading)
}

// HasReading reports whether k has some reading.
func (k Kanji) HasReading() bool {
	return len(k.Readings()) > 0
}

// KanjiReadingDisplay turns a KANJIDIC2-style reading into what the learner
// sees: "た.べる" becomes "た（べる）" and the affix dashes are dropped.
func KanjiReadingDisplay(raw string) string {
	r := strings.Trim(strings.TrimSpace(raw), "-")
	stem, okurigana, ok := strings.Cut(r, ".")
	if !ok || okurigana == "" {
		return stem
	}
	return stem + "（" + okurigana + "）"
}

// KanjiReadingSound returns the hiragana a display reading sounds like, with
// the okurigana kept: "た（べる）" becomes "たべる" and "ニチ" becomes "にち".
func KanjiReadingSound(display string) string {
	return foldKana(strings.NewReplacer("（", "", "）", "").Replace(display))
}

// KanjiReadingStem returns the hiragana of the part of a display reading the
// kanji itself spells: "た（べる）" becomes "た". Readings sharing a stem sound
// alike, so a distractor must not share one with the answer.
func KanjiReadingStem(display string) string {
	stem, _, _ := strings.Cut(display, "（")
	return foldKana(stem)
}

// IsKanjiChar reports whether s is exactly one Han character.
func IsKanjiChar(s string) bool {
	r, size := utf8.DecodeRuneInString(s)
	return size > 0 && size == len(s) && isHan(r)
}

// MergeKanji returns primary followed by fallback entries for characters
// primary lacks. A primary entry missing a gloss borrows it from the fallback
// entry for the same character, so a data pack carrying English glosses only
// keeps the built-in Chinese ones.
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

// kanjiExampleLimit caps the example words kept per character.
const kanjiExampleLimit = 3

// indexKanjiWords maps each kanji character to the words spelling it, easiest
// first: lower JLPT level, then shorter spelling.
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

// levelRank orders JLPT levels from easiest; an unknown level sorts last.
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
