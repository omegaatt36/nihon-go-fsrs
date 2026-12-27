package domain

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemOnyomi tracks the on'yomi drill. A card is one OnyomiRule, keyed by its
// ID, and every question asks it with another kanji.
const ItemOnyomi study.ItemKind = "onyomi"

// OnyomiGuessDirection is the drill's only progress direction.
const OnyomiGuessDirection = "guess"

// OnyomiKanji is one kanji of the on'yomi drill.
type OnyomiKanji struct {
	Char string
	// On lists its on'yomi in katakana, the most common one first.
	On []string
	// Traditional is the form written in Taiwan where it differs from Char.
	Traditional string
	Pinyin      string
	// Taiwanese is the Tâi-lô reading; empty where no rule needs it.
	Taiwanese string
	// Word is a common word read with On[0], and WordReading its kana.
	Word        string
	WordReading string
}

// OnyomiRule predicts part of a kanji's on'yomi from its Mandarin or Taiwanese
// sound. Both were borrowed from the same Middle Chinese reading.
type OnyomiRule struct {
	// ID keys the learners' progress, so it never changes.
	ID string
	// From is the sound the rule starts from and To what it becomes in
	// Japanese. Text explains it, in Mandarin and in English.
	From, FromEN string
	To, ToEN     string
	Text, TextEN string
	// ByTaiwanese marks a rule Mandarin alone cannot answer, so its questions
	// show the Taiwanese reading too.
	ByTaiwanese bool

	covers  func(OnyomiKanji) bool
	follows func(k OnyomiKanji, on string) bool
	wrong   func(OnyomiKanji) []string
	// expected is the reading the rule wrongly leads to, for each kanji whose
	// most common on'yomi breaks it.
	expected map[string]string
}

// ItemKey returns the key progress is stored under.
func (r OnyomiRule) ItemKey() string { return r.ID }

// Follows reports whether k's most common on'yomi is what the rule predicts.
func (r OnyomiRule) Follows(k OnyomiKanji) bool { return r.follows(k, k.On[0]) }

// Agrees reports whether a learner who picked reading for k applied the rule,
// which on an exception is not the same as being right.
func (r OnyomiRule) Agrees(k OnyomiKanji, reading string) bool { return r.follows(k, reading) }

// Kanji returns the kanji the rule says something about, in table order,
// exceptions included.
func (r OnyomiRule) Kanji() []OnyomiKanji {
	var out []OnyomiKanji
	for _, k := range OnyomiKanjiTable {
		if r.covers(k) {
			out = append(out, k)
		}
	}
	return out
}

// Exceptions returns the kanji of Kanji that break the rule.
func (r OnyomiRule) Exceptions() []OnyomiKanji {
	return slices.DeleteFunc(r.Kanji(), r.Follows)
}

// onyomiOptionCount is how many readings a question offers.
const onyomiOptionCount = 4

// Options returns the readings a question about k offers, k's most common
// on'yomi first. The others differ from it only in the part the rule predicts
// where such readings exist, so knowing the rule settles the question. For an
// exception, one of them is the reading the rule leads to.
func (r OnyomiRule) Options(k OnyomiKanji) []string {
	options := []string{k.On[0]}
	if lure, ok := r.expected[k.Char]; ok {
		options = append(options, lure)
	}
	for _, on := range r.wrong(k) {
		if len(options) == onyomiOptionCount {
			break
		}
		if !slices.Contains(options, on) && !slices.Contains(k.On, on) && !r.follows(k, on) {
			options = append(options, on)
		}
	}
	return options
}

// OnyomiRuleByID returns the rule a progress key names.
func OnyomiRuleByID(id string) (OnyomiRule, bool) {
	i := slices.IndexFunc(OnyomiRules, func(r OnyomiRule) bool { return r.ID == id })
	if i < 0 {
		return OnyomiRule{}, false
	}
	return OnyomiRules[i], true
}

// KanjiOf returns the kanji char when the rule covers it.
func (r OnyomiRule) KanjiOf(char string) (OnyomiKanji, bool) {
	for _, k := range OnyomiKanjiTable {
		if k.Char == char {
			return k, r.covers(k)
		}
	}
	return OnyomiKanji{}, false
}

// OnyomiGuess is the first guess a learner made at a kanji they had not
// studied. It measures whether the rules work on new kanji.
type OnyomiGuess struct {
	Char string
	Rule string
	// Taught reports whether the learner had been shown the rule before.
	Taught  bool
	Correct bool
	At      time.Time
}

// OnyomiTally counts guesses right out of all, those made before the learner
// was taught the rule apart from those made after.
type OnyomiTally struct {
	BeforeRight, Before int
	AfterRight, After   int
}

// TallyOnyomiGuesses counts guesses.
func TallyOnyomiGuesses(guesses []OnyomiGuess) OnyomiTally {
	var t OnyomiTally
	for _, g := range guesses {
		right, all := &t.BeforeRight, &t.Before
		if g.Taught {
			right, all = &t.AfterRight, &t.After
		}
		*all++
		if g.Correct {
			*right++
		}
	}
	return t
}

// OnyomiGuessStore keeps the guesses.
type OnyomiGuessStore interface {
	// SaveOnyomiGuess keeps g unless the learner has guessed at the kanji
	// before, so an answer sent again changes nothing.
	SaveOnyomiGuess(ctx context.Context, userID int64, g OnyomiGuess) error
	OnyomiGuesses(ctx context.Context, userID int64) ([]OnyomiGuess, error)
}

// OnyomiRules are in teaching order: the two that hold almost always come
// first.
var OnyomiRules = []OnyomiRule{
	{
		ID:   "n",
		From: "ㄢ、ㄣ 收尾", FromEN: "Mandarin -n",
		To: "ン", ToEN: "ン",
		Text:    "國語以 ㄢ 或 ㄣ 收尾的字，音讀也以 ン 收尾。ㄧㄢ、ㄨㄢ、ㄧㄣ、ㄨㄣ 都算。少見的例外有 肯（コウ）。",
		TextEN:  "A kanji that ends in -n in Mandarin ends in ン in Japanese. A rare exception is 肯 (コウ).",
		covers:  func(k OnyomiKanji) bool { return strings.HasSuffix(pinyinFinal(k.Pinyin), "n") },
		follows: endsIn("ン"),
		wrong:   otherEndings("ツクイウ"),
	},
	{
		ID:   "ng",
		From: "ㄤ、ㄥ 收尾", FromEN: "Mandarin -ng",
		To: "長音 ウ 或 イ", ToEN: "long vowel ウ or イ",
		Text:    "日文沒有 -ng，借字的時候改成長音。前面是 エ 段接 イ（セイ、メイ），其他接 ウ（トウ、ジョウ）。所以分得清 ㄣ 和 ㄥ，就分得清 ン 和長音。少見的例外有 夢（ム）、瓶（ビン）、種（シュ）。",
		TextEN:  "Japanese has no -ng, so it became a long vowel: イ after an e sound (セイ, メイ), ウ after the others (トウ, ジョウ). Rare exceptions are 夢 (ム), 瓶 (ビン) and 種 (シュ).",
		covers:  func(k OnyomiKanji) bool { return strings.HasSuffix(pinyinFinal(k.Pinyin), "ng") },
		follows: endsIn("ウイ"),
		wrong:   otherEndings("ンクツキ"),
	},
	{
		ID:   "k",
		From: "台語 -k 收尾", FromEN: "Taiwanese -k",
		To: "ク 或 キ", ToEN: "ク or キ",
		Text:        "這是入聲字。國語把短促的尾音丟了，台語還留著：台語收 -k，音讀就收 ク 或 キ。前面是 エ 段接 キ（セキ、テキ），其他多半接 ク。",
		TextEN:      "These kanji once ended in a short stop. Mandarin lost it and Taiwanese kept it: a Taiwanese -k is ク or キ in Japanese, キ after an e sound (セキ, テキ) and mostly ク after the others.",
		ByTaiwanese: true,
		covers:      func(k OnyomiKanji) bool { return taiwaneseEnds(k, "k") },
		follows:     endsIn("クキ"),
		wrong:       otherEndings("ツウンチイ"),
		expected:    map[string]string{"室": "シキ"},
	},
	{
		ID:   "h",
		From: "ㄏ 開頭", FromEN: "Mandarin h-",
		To: "カ 行或 ガ 行", ToEN: "k- or g-",
		Text:     "古代日文沒有 ㄏ 這個音，用最接近的 カ 行來唸，所以 海 是 カイ，不是 ハイ。例外多半是 ㄏㄨ 開頭的字，有的 ㄏ 整個不見了。",
		TextEN:   "Old Japanese had no h like the Mandarin one and used k instead, so 海 is カイ, not ハイ. Most exceptions start with hu- in Mandarin, where the h could disappear altogether.",
		covers:   func(k OnyomiKanji) bool { return strings.HasPrefix(pinyinFinal(k.Pinyin), "h") },
		follows:  startsIn("カガ"),
		wrong:    otherRows("ハサタマラワアナ"),
		expected: map[string]string{"絵": "カイ", "横": "コウ", "黄": "コウ", "話": "カ", "和": "カ"},
	},
	{
		ID:   "jqx",
		From: "ㄐㄑㄒ 開頭，聽台語", FromEN: "Mandarin j-, q-, x-, by Taiwanese",
		To: "カ 行或 サ 行", ToEN: "k- or s-",
		Text:        "國語的 ㄐㄑㄒ 混了兩種音，台語還分得開。台語是 k、kh、h 開頭，音讀在 カ、ガ 行；台語是 ts、tsh、s 開頭，音讀在 サ、ザ 行。九（kiú）是 キュウ，酒（tsiú）是 シュ。",
		TextEN:      "Mandarin j, q and x merged two old sounds that Taiwanese keeps apart. Taiwanese k-, kh- or h- is k- or g- in Japanese, and ts-, tsh- or s- is s- or z-: 九 (kiú) is キュウ, 酒 (tsiú) is シュ.",
		ByTaiwanese: true,
		covers: func(k OnyomiKanji) bool {
			return strings.ContainsAny(firstLetter(k.Pinyin), "jqx")
		},
		follows: func(k OnyomiKanji, on string) bool {
			if velar(k) {
				return startsIn("カガ")(k, on)
			}
			return startsIn("サザ")(k, on)
		},
		wrong: func(k OnyomiKanji) []string {
			if velar(k) {
				return otherRows("サタザハラナマ")(k)
			}
			return otherRows("カタガハラナマ")(k)
		},
	},
	{
		ID:   "t",
		From: "台語 -t 收尾", FromEN: "Taiwanese -t",
		To: "ツ 或 チ", ToEN: "ツ or チ",
		Text:        "也是入聲字。台語收 -t，舌尖停在牙齒後面，音讀就收 ツ，少數收 チ（イチ、ハチ、ニチ）。食、植、直 古時候是 -k，台語後來才變成 -t，所以音讀還是 ク。",
		TextEN:      "Another short stop. A Taiwanese -t is ツ in Japanese, or チ in a few (イチ, ハチ, ニチ). 食, 植 and 直 ended in -k long ago and changed only in Taiwanese, so they keep ク.",
		ByTaiwanese: true,
		covers:      func(k OnyomiKanji) bool { return taiwaneseEnds(k, "t") },
		follows:     endsIn("ツチ"),
		wrong:       otherEndings("クキウンイ"),
		expected:    map[string]string{"食": "シツ", "植": "シツ", "直": "チツ", "不": "フツ"},
	},
	{
		ID:   "f",
		From: "ㄈ 開頭", FromEN: "Mandarin f-",
		To: "ハ 行或 バ 行", ToEN: "h- or b-",
		Text:    "ㄈ 在日文裡是 ハ 行，有些變濁音 バ 行。不只 フ，ハ、ヒ、ヘ、ホ 都有：飯 是 ハン，方 是 ホウ。",
		TextEN:  "Mandarin f- is h- in Japanese, sometimes b-, and not only フ: 飯 is ハン and 方 is ホウ.",
		covers:  func(k OnyomiKanji) bool { return strings.HasPrefix(pinyinFinal(k.Pinyin), "f") },
		follows: startsIn("ハバ"),
		wrong:   otherRows("カマサタアラナ"),
	},
	{
		ID:   "ao",
		From: "ㄠ 收尾", FromEN: "Mandarin -ao",
		To: "長音 ウ", ToEN: "long vowel ウ",
		Text:     "ㄠ 變成 オウ，ㄧㄠ 多半變成 ョウ：高 是 コウ，小 是 ショウ。唸起來沒有 ㄠ 的 a 了。例外是古時候的入聲字，台語聽得出來：薬 io̍k、角 kak。",
		TextEN:   "Mandarin -ao is オウ and -iao is mostly ョウ: 高 is コウ, 小 is ショウ. The a sound is gone. The exceptions once ended in a stop, which Taiwanese still has: 薬 io̍k, 角 kak.",
		covers:   func(k OnyomiKanji) bool { return strings.HasSuffix(pinyinFinal(k.Pinyin), "ao") },
		follows:  endsIn("ウ"),
		wrong:    otherEndings("ンクツイ"),
		expected: map[string]string{"薬": "ヨウ", "角": "コウ"},
	},
	{
		ID:   "ian",
		From: "ㄧㄢ 收尾", FromEN: "Mandarin -ian, yan",
		To: "エン", ToEN: "エン",
		Text:     "ㄧㄢ 變成 エン，前面的 ㄧ 不見了：天 是 テン，電 是 デン，見 是 ケン。例外會變成 アン。",
		TextEN:   "Mandarin -ian is エン, without the i: 天 is テン, 電 is デン, 見 is ケン. The exceptions have アン.",
		covers:   func(k OnyomiKanji) bool { f := pinyinFinal(k.Pinyin); return strings.HasSuffix(f, "ian") || f == "yan" },
		follows:  func(_ OnyomiKanji, on string) bool { return onyomiShape(on) == "エン" },
		wrong:    otherVowelsBeforeN,
		expected: map[string]string{"間": "ケン", "岩": "ゲン", "顔": "ゲン"},
	},
	{
		ID:   "p",
		From: "台語 -p 收尾", FromEN: "Taiwanese -p",
		To: "長音 ウ", ToEN: "long vowel ウ",
		Text:        "最後一種入聲字。台語收 -p，嘴唇會閉起來。日文古時候寫成 フ，後來唸成長音 ウ：十（si̍p）是 ジュウ。例外會收 ツ，像 立（リツ）、接（セツ）、雑（ザツ）。",
		TextEN:      "The last short stop. A Taiwanese -p was written フ in old Japanese and became the long vowel ウ: 十 (si̍p) is ジュウ. The exceptions end in ツ, such as 立 (リツ), 接 (セツ) and 雑 (ザツ).",
		ByTaiwanese: true,
		covers:      func(k OnyomiKanji) bool { return taiwaneseEnds(k, "p") },
		follows:     endsIn("ウ"),
		wrong:       otherEndings("ツクンキ"),
		expected:    map[string]string{"立": "リュウ"},
	},
}

func taiwaneseEnds(k OnyomiKanji, stop string) bool { return strings.HasSuffix(k.Taiwanese, stop) }

// velar reports whether k starts with k, kh or h in Taiwanese.
func velar(k OnyomiKanji) bool { return strings.ContainsAny(firstLetter(k.Taiwanese), "kh") }

func firstLetter(s string) string {
	_, size := utf8.DecodeRuneInString(s)
	return s[:size]
}
