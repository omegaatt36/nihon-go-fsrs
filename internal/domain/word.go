package domain

import (
	"strings"
	"unicode/utf8"
)

// JLPTLevel tags a vocabulary entry with its JLPT band (N5..N1).
// It is a string so the UI can surface it without an extra mapping table.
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

// WordSet is the practice segment surfaced to the learner for vocabulary. It
// collapses JLPTLevel into the segments the UI exposes: n5..n1 and all.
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

// Label returns the practice-set label (N5 / … / 全級) served to the
// frontend in the bootstrap labels.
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

// Matches reports whether a word of the given JLPT level belongs to s.
// SetAllWords matches any level.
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

// WordDirection selects which way a vocabulary question runs. Words carry both kanji and kana forms, so the
// forward direction has two variants (kanji→reading, reading→meaning). Reverse shows the gloss and asks for the word.
type WordDirection string

const (
	// WordKanjiReading shows the kanji and asks for the kana reading.
	WordKanjiReading WordDirection = "kanji_to_reading"
	// WordReadingMeaning shows the kana reading and asks for the English meaning.
	WordReadingMeaning WordDirection = "reading_to_meaning"
	// WordMeaningReading shows the English meaning and asks for the kanji word.
	WordMeaningReading WordDirection = "meaning_to_reading"
	// WordListening plays the native audio clip and asks for the English
	// meaning. Entries without an Audio clip are excluded (see Word.HasAudio).
	WordListening WordDirection = "listening"
	// WordListeningWord plays the native audio clip and asks which written
	// word was said, so a learner who reads kanji well links each sound to
	// its spelling. Only words with kanji and an Audio clip are asked.
	WordListeningWord WordDirection = "listening_to_word"
	// WordByShape is a drill mode, never a stored direction: each word is
	// asked the way its written shape calls for, kanji → reading for a word
	// with kanji and reading → meaning for a kana-only word. It suits a
	// learner who already reads Chinese characters.
	WordByShape WordDirection = "by_shape"
)

// Valid reports whether d is a supported WordDirection.
func (d WordDirection) Valid() bool {
	switch d {
	case WordKanjiReading, WordReadingMeaning, WordMeaningReading, WordListening, WordListeningWord:
		return true
	default:
		return false
	}
}

// Label returns the practice-direction breadcrumb text (漢字 → 讀音 /
// 讀音 → 意思 / 意思 → 漢字 / 聽力 / 聽音 → 漢字) served to the frontend in the bootstrap labels.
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

// Listening reports whether d plays the audio clip as its prompt.
func (d WordDirection) Listening() bool {
	return d == WordListening || d == WordListeningWord
}

// Default returns d when valid, WordKanjiReading otherwise. It centralizes
// the fallback so a bad query never fails the UI.
func (d WordDirection) Default() WordDirection {
	if d.Valid() {
		return d
	}
	return WordKanjiReading
}

// DefaultMode is Default for a round's drill mode, which can also be
// WordByShape.
func (d WordDirection) DefaultMode() WordDirection {
	if d == WordByShape {
		return d
	}
	return d.Default()
}

// ByShape reports whether a round in mode d asks a kana-only word its meaning
// instead of leaving it out. WordKanjiReading does too: such a word has no
// kanji to read, and a level or lesson that never asked it could not be
// finished.
func (d WordDirection) ByShape() bool {
	return d == WordByShape || d == WordKanjiReading
}

// Word is a vocabulary entry: kanji spelling, kana reading, Hepburn romaji, short gloss, long definition,
// example sentence pair, optional audio filename, and the JLPT level.
type Word struct {
	Kanji  string
	Kana   string
	Romaji string
	Simple string
	// SimpleEN is Simple in English, for words whose Simple is in another language: the English
	// interface shows it in Simple's place. Simple alone drives the verb and adjective classification.
	SimpleEN       string `json:",omitempty"`
	English        string
	ExampleJP      string
	ExampleEN      string
	Audio          string
	ExampleAudio   string `json:",omitempty"`
	PitchDemoAudio string `json:",omitempty"`
	PitchDemoText  string `json:",omitempty"`
	Level          JLPTLevel
	// Alts holds equally acceptable alternate spellings of Kanji, extracted by cmd/pack-anki from deck
	// headwords like "会う・逢う・遭う". Empty for a single accepted spelling, and never includes Kanji itself.
	Alts []string
	// Pitch lists the pitch-accent numbers of Kana, as the decks' 声调 field gives them: 0 is flat (low, then
	// high) and n falls after the n-th mora (1 is high first). Two numbers mean two accepted accents. Empty
	// when the deck carries none. A number past the last mora is a deck error the renderer ignores.
	Pitch []int
	// FalseFriend warns that Kanji means something else in Chinese, in the
	// pack's language; FalseFriendEN is the same note in English. Both are
	// empty for an ordinary word. MarkFalseFriends fills in the built-in notes.
	FalseFriend   string `json:",omitempty"`
	FalseFriendEN string `json:",omitempty"`
}

// Gloss returns the short gloss for the interface language: SimpleEN in English when the word has one,
// else Simple, so a word without an English gloss keeps the meaning it has.
func (w Word) Gloss(english bool) string {
	if english && w.SimpleEN != "" {
		return w.SimpleEN
	}
	return w.Simple
}

// HasKanji reports whether w supports a kanji→reading question (see
// SplitAffixes). It rejects kana-only words, loanwords, and mismatched pairs.
func (w Word) HasKanji() bool {
	_, ok := SplitAffixes(w.Kanji, w.Kana)
	return ok
}

// KanaOnly reports whether w is usually written in kana, so its entry has no
// other spelling.
func (w Word) KanaOnly() bool { return w.Kanji == "" || w.Kanji == w.Kana }

// HasAudio reports whether w can serve the listening direction: Audio names an embedded clip.
// Entries without a clip are excluded at the candidate-pool stage, because the prompt would be silent.
func (w Word) HasAudio() bool {
	return w.Audio != ""
}

// ItemKey returns the progress key: Kanji+"\t"+Kana. The composite
// key keeps homophones — same Kana, different Kanji — in separate memory states.
func (w Word) ItemKey() string {
	return w.Kanji + "\t" + w.Kana
}

// WordKeyLabel writes a word's item key as 漢字(かな), or the kana alone.
func WordKeyLabel(key string) string {
	spelling, reading, _ := strings.Cut(key, "\t")
	if reading == "" || reading == spelling {
		return spelling
	}
	return spelling + "(" + reading + ")"
}

// smallMoraKana are the contracted-sound (拗音) and small-vowel kana in both syllabaries
// that fold into the preceding mora rather than starting a mora of their own.
var smallMoraKana = map[rune]struct{}{
	'ゃ': {}, 'ゅ': {}, 'ょ': {},
	'ぁ': {}, 'ぃ': {}, 'ぅ': {}, 'ぇ': {}, 'ぉ': {},
	'ャ': {}, 'ュ': {}, 'ョ': {},
	'ァ': {}, 'ィ': {}, 'ゥ': {}, 'ェ': {}, 'ォ': {},
}

// Morae splits a kana reading into its morae, folding a trailing small kana
// into the mora before it. Distractor similarity needs the mora text, not just a count.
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

// MoraCount returns the number of morae (拍) in a kana reading (see Morae).
// Distractor selection uses it so options cannot be narrowed by rune count.
func MoraCount(kana string) int {
	return len(Morae(kana))
}
