package domain

import (
	"strings"
	"unicode/utf8"
)

type JLPTLevel string

const (
	LevelN5 JLPTLevel = "N5"
	LevelN4 JLPTLevel = "N4"
	LevelN3 JLPTLevel = "N3"
	LevelN2 JLPTLevel = "N2"
	LevelN1 JLPTLevel = "N1"
)

func (l JLPTLevel) Valid() bool {
	switch l {
	case LevelN5, LevelN4, LevelN3, LevelN2, LevelN1:
		return true
	default:
		return false
	}
}

type WordSet string

const (
	SetN5       WordSet = "n5"
	SetN4       WordSet = "n4"
	SetN3       WordSet = "n3"
	SetN2       WordSet = "n2"
	SetN1       WordSet = "n1"
	SetAllWords WordSet = "all"
)

func (s WordSet) Valid() bool {
	switch s {
	case SetN5, SetN4, SetN3, SetN2, SetN1, SetAllWords:
		return true
	default:
		return false
	}
}

func (s WordSet) Label() string {
	switch s {
	case SetN5:
		return "N5"
	case SetN4:
		return "N4"
	case SetN3:
		return "N3"
	case SetN2:
		return "N2"
	case SetN1:
		return "N1"
	case SetAllWords:
		return "全級"
	default:
		return ""
	}
}

func (s WordSet) Matches(level JLPTLevel) bool {
	switch s {
	case SetAllWords:
		return true
	case SetN5:
		return level == LevelN5
	case SetN4:
		return level == LevelN4
	case SetN3:
		return level == LevelN3
	case SetN2:
		return level == LevelN2
	case SetN1:
		return level == LevelN1
	default:
		return false
	}
}

type WordDirection string

const (
	WordKanjiReading   WordDirection = "kanji_to_reading"
	WordReadingMeaning WordDirection = "reading_to_meaning"
	WordMeaningReading WordDirection = "meaning_to_reading"
	WordListening      WordDirection = "listening"
	WordListeningWord  WordDirection = "listening_to_word"
	WordByShape        WordDirection = "by_shape"
)

func (d WordDirection) Valid() bool {
	switch d {
	case WordKanjiReading, WordReadingMeaning, WordMeaningReading, WordListening, WordListeningWord:
		return true
	default:
		return false
	}
}

func (d WordDirection) Label() string {
	switch d {
	case WordKanjiReading:
		return "漢字 → 讀音"
	case WordReadingMeaning:
		return "讀音 → 意思"
	case WordMeaningReading:
		return "意思 → 漢字"
	case WordListening:
		return "聽力"
	case WordListeningWord:
		return "聽音 → 漢字"
	case WordByShape:
		return "先學讀音"
	default:
		return ""
	}
}

func (d WordDirection) Listening() bool {
	return d == WordListening || d == WordListeningWord
}

func (d WordDirection) Default() WordDirection {
	if d.Valid() {
		return d
	}
	return WordKanjiReading
}

func (d WordDirection) DefaultMode() WordDirection {
	if d == WordByShape {
		return d
	}
	return d.Default()
}

func (d WordDirection) ByShape() bool {
	return d == WordByShape || d == WordKanjiReading
}

type Word struct {
	Kanji          string
	Kana           string
	Romaji         string
	Simple         string
	SimpleEN       string `json:",omitempty"`
	English        string
	ExampleJP      string
	ExampleEN      string
	Audio          string
	ExampleAudio   string `json:",omitempty"`
	PitchDemoAudio string `json:",omitempty"`
	PitchDemoText  string `json:",omitempty"`
	Level          JLPTLevel
	Alts           []string
	Pitch          []int
	FalseFriend    string `json:",omitempty"`
	FalseFriendEN  string `json:",omitempty"`
}

func (w Word) Gloss(english bool) string {
	if english && w.SimpleEN != "" {
		return w.SimpleEN
	}
	return w.Simple
}

func (w Word) HasKanji() bool {
	_, ok := SplitAffixes(w.Kanji, w.Kana)
	return ok
}

func (w Word) KanaOnly() bool { return w.Kanji == "" || w.Kanji == w.Kana }

func (w Word) HasAudio() bool {
	return w.Audio != ""
}

type WordFilter func(pool []Word) []Word

func (w Word) ItemKey() string {
	return w.Kanji + "\t" + w.Kana
}

func ItemKeyText(key string) string {
	written, reading, ok := strings.Cut(key, "\t")
	if !ok || written == reading || reading == "" {
		return written
	}
	return written + "（" + reading + "）"
}

func WordKeyLabel(key string) string {
	spelling, reading, _ := strings.Cut(key, "\t")
	if reading == "" || reading == spelling {
		return spelling
	}
	return spelling + "(" + reading + ")"
}

var smallMoraKana = map[rune]struct{}{
	'ゃ': {}, 'ゅ': {}, 'ょ': {},
	'ぁ': {}, 'ぃ': {}, 'ぅ': {}, 'ぇ': {}, 'ぉ': {},
	'ャ': {}, 'ュ': {}, 'ョ': {},
	'ァ': {}, 'ィ': {}, 'ゥ': {}, 'ェ': {}, 'ォ': {},
}

func Morae(kana string) []string {
	out := make([]string, 0, utf8.RuneCountInString(kana))
	for _, r := range kana {
		if _, small := smallMoraKana[r]; small && len(out) > 0 {
			out[len(out)-1] += string(r)
			continue
		}
		out = append(out, string(r))
	}
	return out
}

func MoraCount(kana string) int {
	return len(Morae(kana))
}
