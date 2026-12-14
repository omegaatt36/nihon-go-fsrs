package domain

import "slices"

// Mode selects which kana syllabary a question draws from.
type Mode string

const (
	ModeHiragana Mode = "hiragana"
	ModeKatakana Mode = "katakana"
)

func (m Mode) Valid() bool {
	switch m {
	case ModeHiragana, ModeKatakana:
		return true
	default:
		return false
	}
}

// Label returns the label shown in the settings summary and quiz
// breadcrumb, served to the frontend in the bootstrap labels.
func (m Mode) Label() string {
	switch m {
	case ModeHiragana:
		return "平假名"
	case ModeKatakana:
		return "片假名"
	default:
		return ""
	}
}

// Direction selects which way a quiz question runs: romaji → kana, kana →
// romaji, audio → kana, or romaji → a handwritten kana.
type Direction string

const (
	// DirectionForward prompts with romaji. DirectionReverse prompts with
	// a kana glyph. DirectionListening prompts with the kana's audio clip.
	// DirectionWriting prompts with romaji and its clip; the learner writes
	// the kana by hand and grades the drawing against the glyph themselves.
	DirectionForward   Direction = "forward"
	DirectionReverse   Direction = "reverse"
	DirectionListening Direction = "listening"
	DirectionWriting   Direction = "writing"
)

func (d Direction) Valid() bool {
	switch d {
	case DirectionForward, DirectionReverse, DirectionListening, DirectionWriting:
		return true
	default:
		return false
	}
}

// Label returns the practice-direction breadcrumb text (羅馬拼音 → 假名 /
// 假名 → 羅馬拼音) served to the frontend in the bootstrap labels.
func (d Direction) Label() string {
	switch d {
	case DirectionForward:
		return "羅馬拼音 → 假名"
	case DirectionReverse:
		return "假名 → 羅馬拼音"
	case DirectionListening:
		return "聽音 → 假名"
	case DirectionWriting:
		return "手寫假名"
	default:
		return ""
	}
}

// KanaKind tags a kana by its phonological class. The practice selector
// (KanaSet) maps several kinds onto one practice segment.
type KanaKind string

const (
	// KindSeion is the unvoiced clear sound (the 46 modern gojuon).
	KindSeion KanaKind = "seion"
	// KindDakuon is the voiced mark (てん) sound, for example が・だ・ば.
	KindDakuon KanaKind = "dakuon"
	// KindHandakuon is the half-voiced (まる) sound, for example ぱ・ぴ・ぷ.
	KindHandakuon KanaKind = "handakuon"
	// KindYoon is the contracted sound (拗音), for example きゃ・しゅ・ちょ.
	KindYoon KanaKind = "yoon"
	// KindGaikoku is a foreign-loanword sound (外来音) like ファ・ティ・ヴ.
	// Katakana only. Hiragana repeats the katakana form, which doubles as the ItemKey and audio key.
	KindGaikoku KanaKind = "gaikoku"
)

// Valid reports whether k is a supported KanaKind.
func (k KanaKind) Valid() bool {
	switch k {
	case KindSeion, KindDakuon, KindHandakuon, KindYoon, KindGaikoku:
		return true
	default:
		return false
	}
}

// KanaSet is the practice segment surfaced to the learner. It collapses
// KanaKind into seion, dakuon (with handakuon), yoon, gaikoku, and all.
type KanaSet string

const (
	SetSeion  KanaSet = "seion"
	SetDakuon KanaSet = "dakuon"
	SetYoon   KanaSet = "yoon"
	// SetGaikoku is the extended-katakana segment no other set contains.
	// Every entry renders the same glyph under either mode.
	SetGaikoku KanaSet = "gaikoku"
	SetAll     KanaSet = "all"
)

func (s KanaSet) Valid() bool {
	switch s {
	case SetSeion, SetDakuon, SetYoon, SetGaikoku, SetAll:
		return true
	default:
		return false
	}
}

// Label returns the practice-segment label (清音 / 濁音/半濁音 /
// 拗音 / 全部) served to the frontend in the bootstrap labels.
func (s KanaSet) Label() string {
	switch s {
	case SetSeion:
		return "清音"
	case SetDakuon:
		return "濁音/半濁音"
	case SetYoon:
		return "拗音"
	case SetGaikoku:
		return "外來音"
	case SetAll:
		return "全部"
	default:
		return ""
	}
}

// Matches reports whether a kana of this kind belongs to the given practice
// set. SetAll matches any kind.
func (s KanaSet) Matches(kind KanaKind) bool {
	switch s {
	case SetAll:
		return true
	case SetSeion:
		return kind == KindSeion
	case SetDakuon:
		return kind == KindDakuon || kind == KindHandakuon
	case SetYoon:
		return kind == KindYoon
	case SetGaikoku:
		return kind == KindGaikoku
	default:
		return false
	}
}

// PracticeMode returns the syllabary a question on this set uses. Loanword sounds
// exist only in katakana, so the loanword set always practises katakana.
func (s KanaSet) PracticeMode(m Mode) Mode {
	if s == SetGaikoku {
		return ModeKatakana
	}
	return m
}

// Kana is one row of the kana tables: the same sound written in both
// syllabaries, plus its Hepburn romaji and its kind.
type Kana struct {
	Hiragana string
	Katakana string
	Romaji   string
	Kind     KanaKind
}

func (k Kana) Char(m Mode) string {
	if m == ModeKatakana {
		return k.Katakana
	}
	return k.Hiragana
}

// ItemKey identifies the sound for the shared daily plan. Progress directions
// distinguish its hiragana and katakana cards.
func (k Kana) ItemKey() string {
	return k.Hiragana
}

// PracticeMode returns the syllabary this kana is practised in. Loanword sounds
// exist only in katakana, so their questions and progress always use ModeKatakana.
func (k Kana) PracticeMode(m Mode) Mode {
	if k.Kind == KindGaikoku {
		return ModeKatakana
	}
	return m
}

// IsLoanwordKey reports whether key is the ItemKey of a loanword sound.
func IsLoanwordKey(key string) bool {
	_, ok := loanwordKeys[key]
	return ok
}

// Gojuon is the modern 46-kana seion table, the seion-only subset. Dakuon,
// Handakuon, and Yoon hold the other classes. All joins every kind.
var Gojuon = []Kana{
	{"あ", "ア", "a", KindSeion},
	{"い", "イ", "i", KindSeion},
	{"う", "ウ", "u", KindSeion},
	{"え", "エ", "e", KindSeion},
	{"お", "オ", "o", KindSeion},
	{"か", "カ", "ka", KindSeion},
	{"き", "キ", "ki", KindSeion},
	{"く", "ク", "ku", KindSeion},
	{"け", "ケ", "ke", KindSeion},
	{"こ", "コ", "ko", KindSeion},
	{"さ", "サ", "sa", KindSeion},
	{"し", "シ", "shi", KindSeion},
	{"す", "ス", "su", KindSeion},
	{"せ", "セ", "se", KindSeion},
	{"そ", "ソ", "so", KindSeion},
	{"た", "タ", "ta", KindSeion},
	{"ち", "チ", "chi", KindSeion},
	{"つ", "ツ", "tsu", KindSeion},
	{"て", "テ", "te", KindSeion},
	{"と", "ト", "to", KindSeion},
	{"な", "ナ", "na", KindSeion},
	{"に", "ニ", "ni", KindSeion},
	{"ぬ", "ヌ", "nu", KindSeion},
	{"ね", "ネ", "ne", KindSeion},
	{"の", "ノ", "no", KindSeion},
	{"は", "ハ", "ha", KindSeion},
	{"ひ", "ヒ", "hi", KindSeion},
	{"ふ", "フ", "fu", KindSeion},
	{"へ", "ヘ", "he", KindSeion},
	{"ほ", "ホ", "ho", KindSeion},
	{"ま", "マ", "ma", KindSeion},
	{"み", "ミ", "mi", KindSeion},
	{"む", "ム", "mu", KindSeion},
	{"め", "メ", "me", KindSeion},
	{"も", "モ", "mo", KindSeion},
	{"や", "ヤ", "ya", KindSeion},
	{"ゆ", "ユ", "yu", KindSeion},
	{"よ", "ヨ", "yo", KindSeion},
	{"ら", "ラ", "ra", KindSeion},
	{"り", "リ", "ri", KindSeion},
	{"る", "ル", "ru", KindSeion},
	{"れ", "レ", "re", KindSeion},
	{"ろ", "ロ", "ro", KindSeion},
	{"わ", "ワ", "wa", KindSeion},
	{"を", "ヲ", "wo", KindSeion},
	{"ん", "ン", "n", KindSeion},
}

// Dakuon is the 20-row voiced set (g, z, d, b rows).
var Dakuon = []Kana{
	{"が", "ガ", "ga", KindDakuon},
	{"ぎ", "ギ", "gi", KindDakuon},
	{"ぐ", "グ", "gu", KindDakuon},
	{"げ", "ゲ", "ge", KindDakuon},
	{"ご", "ゴ", "go", KindDakuon},
	{"ざ", "ザ", "za", KindDakuon},
	{"じ", "ジ", "ji", KindDakuon},
	{"ず", "ズ", "zu", KindDakuon},
	{"ぜ", "ゼ", "ze", KindDakuon},
	{"ぞ", "ゾ", "zo", KindDakuon},
	{"だ", "ダ", "da", KindDakuon},
	{"ぢ", "ヂ", "di", KindDakuon},
	{"づ", "ヅ", "zu", KindDakuon},
	{"で", "デ", "de", KindDakuon},
	{"ど", "ド", "do", KindDakuon},
	{"ば", "バ", "ba", KindDakuon},
	{"び", "ビ", "bi", KindDakuon},
	{"ぶ", "ブ", "bu", KindDakuon},
	{"べ", "ベ", "be", KindDakuon},
	{"ぼ", "ボ", "bo", KindDakuon},
}

// Handakuon is the 5-row half-voiced set (p-row).
var Handakuon = []Kana{
	{"ぱ", "パ", "pa", KindHandakuon}, {"ぴ", "ピ", "pi", KindHandakuon}, {"ぷ", "プ", "pu", KindHandakuon}, {"ぺ", "ペ", "pe", KindHandakuon}, {"ぽ", "ポ", "po", KindHandakuon},
}

// Yoon is the 33 contracted-sound set spanning seion-, dakuon-, and
// handakuon-based yoon (kya…pyo).
var Yoon = []Kana{
	// seion-based yoon
	{"きゃ", "キャ", "kya", KindYoon},
	{"きゅ", "キュ", "kyu", KindYoon},
	{"きょ", "キョ", "kyo", KindYoon},
	{"しゃ", "シャ", "sha", KindYoon},
	{"しゅ", "シュ", "shu", KindYoon},
	{"しょ", "ショ", "sho", KindYoon},
	{"ちゃ", "チャ", "cha", KindYoon},
	{"ちゅ", "チュ", "chu", KindYoon},
	{"ちょ", "チョ", "cho", KindYoon},
	{"にゃ", "ニャ", "nya", KindYoon},
	{"にゅ", "ニュ", "nyu", KindYoon},
	{"にょ", "ニョ", "nyo", KindYoon},
	{"ひゃ", "ヒャ", "hya", KindYoon},
	{"ひゅ", "ヒュ", "hyu", KindYoon},
	{"ひょ", "ヒョ", "hyo", KindYoon},
	{"みゃ", "ミャ", "mya", KindYoon},
	{"みゅ", "ミュ", "myu", KindYoon},
	{"みょ", "ミョ", "myo", KindYoon},
	{"りゃ", "リャ", "rya", KindYoon},
	{"りゅ", "リュ", "ryu", KindYoon},
	{"りょ", "リョ", "ryo", KindYoon},
	// dakuon-based yoon
	{"ぎゃ", "ギャ", "gya", KindYoon},
	{"ぎゅ", "ギュ", "gyu", KindYoon},
	{"ぎょ", "ギョ", "gyo", KindYoon},
	{"じゃ", "ジャ", "ja", KindYoon},
	{"じゅ", "ジュ", "ju", KindYoon},
	{"じょ", "ジョ", "jo", KindYoon},
	{"びゃ", "ビャ", "bya", KindYoon},
	{"びゅ", "ビュ", "byu", KindYoon},
	{"びょ", "ビョ", "byo", KindYoon},
	// handakuon-based yoon
	{"ぴゃ", "ピャ", "pya", KindYoon},
	{"ぴゅ", "ピュ", "pyu", KindYoon},
	{"ぴょ", "ピョ", "pyo", KindYoon},
}

// Gaikoku is the extended-katakana set of loanword sounds absent from the
// classical tables. Hiragana repeats the katakana spelling (see KindGaikoku).
var Gaikoku = []Kana{
	{"ファ", "ファ", "fa", KindGaikoku},
	{"フィ", "フィ", "fi", KindGaikoku},
	{"フェ", "フェ", "fe", KindGaikoku},
	{"フォ", "フォ", "fo", KindGaikoku},
	{"フュ", "フュ", "fyu", KindGaikoku},
	{"ヴ", "ヴ", "vu", KindGaikoku},
	{"ヴァ", "ヴァ", "va", KindGaikoku},
	{"ヴィ", "ヴィ", "vi", KindGaikoku},
	{"ヴェ", "ヴェ", "ve", KindGaikoku},
	{"ヴォ", "ヴォ", "vo", KindGaikoku},
	{"ティ", "ティ", "ti", KindGaikoku},
	{"トゥ", "トゥ", "tu", KindGaikoku},
	{"テュ", "テュ", "tyu", KindGaikoku},
	{"ディ", "ディ", "di", KindGaikoku},
	{"ドゥ", "ドゥ", "du", KindGaikoku},
	{"デュ", "デュ", "dyu", KindGaikoku},
	{"ツァ", "ツァ", "tsa", KindGaikoku},
	{"ツィ", "ツィ", "tsi", KindGaikoku},
	{"ツェ", "ツェ", "tse", KindGaikoku},
	{"ツォ", "ツォ", "tso", KindGaikoku},
	{"シェ", "シェ", "she", KindGaikoku},
	{"チェ", "チェ", "che", KindGaikoku},
	{"ジェ", "ジェ", "je", KindGaikoku},
}

// All is every kana across all kinds. It is the source the practice engine
// filters by KanaSet.
var All = concat(Gojuon, Dakuon, Handakuon, Yoon, Gaikoku)

var loanwordKeys = func() map[string]struct{} {
	keys := make(map[string]struct{}, len(Gaikoku))
	for _, k := range Gaikoku {
		keys[k.ItemKey()] = struct{}{}
	}
	return keys
}()

func concat(slices ...[]Kana) []Kana {
	var n int
	for _, s := range slices {
		n += len(s)
	}
	out := make([]Kana, 0, n)
	for _, s := range slices {
		out = append(out, s...)
	}
	return out
}

// hiraganaConfusables and katakanaConfusables group shape-confusable kana
// per syllabary for distractor selection (see ConfusableRomaji).
var hiraganaConfusables = [][]string{
	{"sa", "chi"},
	{"shi", "tsu"},
	{"ne", "re", "wa"},
	{"ru", "ro"},
	{"ha", "ho", "ma"},
	{"nu", "me"},
	{"a", "o"},
	{"ki", "sa"},
	{"i", "ri"},
	{"ta", "na"},
	{"ku", "he"},
	{"su", "mu"},
	{"so", "ro"},
	{"u", "wa"},
	{"ma", "mo"},
	{"tsu", "su"},
}

var katakanaConfusables = [][]string{
	{"so", "n"},
	{"shi", "tsu"},
	{"ku", "ke"},
	{"a", "ma"},
	{"ko", "yu"},
	{"su", "nu"},
	{"chi", "te"},
	{"na", "me"},
	{"n", "ri"},
	{"so", "ri"},
	{"ta", "ma"},
	{"sa", "ki"},
	{"u", "wa"},
	{"ru", "ro"},
	{"i", "ni"},
	{"wa", "ku"},
}

// ConfusableRomaji returns every romaji shape-confusable with r in mode's table, without r itself.
// A nil result means no modeled partner, and callers then draw random distractors.
func ConfusableRomaji(mode Mode, r string) []string {
	table := hiraganaConfusables
	if mode == ModeKatakana {
		table = katakanaConfusables
	}

	var out []string
	for _, group := range table {
		if !slices.Contains(group, r) {
			continue
		}
		for _, member := range group {
			if member != r && !slices.Contains(out, member) {
				out = append(out, member)
			}
		}
	}
	return out
}
