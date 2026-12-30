package domain

import (
	"slices"
	"strings"
)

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

type Direction string

const (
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

type KanaKind string

const (
	KindSeion     KanaKind = "seion"
	KindDakuon    KanaKind = "dakuon"
	KindHandakuon KanaKind = "handakuon"
	KindYoon      KanaKind = "yoon"
	KindGaikoku   KanaKind = "gaikoku"
)

func (k KanaKind) Valid() bool {
	switch k {
	case KindSeion, KindDakuon, KindHandakuon, KindYoon, KindGaikoku:
		return true
	default:
		return false
	}
}

type KanaSet string

const (
	SetSeion   KanaSet = "seion"
	SetDakuon  KanaSet = "dakuon"
	SetYoon    KanaSet = "yoon"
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

func (s KanaSet) PracticeMode(m Mode) Mode {
	if s == SetGaikoku {
		return ModeKatakana
	}
	return m
}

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

func (k Kana) ItemKey() string {
	return k.Hiragana
}

func (k Kana) PracticeMode(m Mode) Mode {
	if k.Kind == KindGaikoku {
		return ModeKatakana
	}
	return m
}

func IsLoanwordKey(key string) bool {
	_, ok := loanwordKeys[key]
	return ok
}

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

var Handakuon = []Kana{
	{"ぱ", "パ", "pa", KindHandakuon}, {"ぴ", "ピ", "pi", KindHandakuon}, {"ぷ", "プ", "pu", KindHandakuon}, {"ぺ", "ペ", "pe", KindHandakuon}, {"ぽ", "ポ", "po", KindHandakuon},
}

var Yoon = []Kana{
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
	{"ぎゃ", "ギャ", "gya", KindYoon},
	{"ぎゅ", "ギュ", "gyu", KindYoon},
	{"ぎょ", "ギョ", "gyo", KindYoon},
	{"じゃ", "ジャ", "ja", KindYoon},
	{"じゅ", "ジュ", "ju", KindYoon},
	{"じょ", "ジョ", "jo", KindYoon},
	{"びゃ", "ビャ", "bya", KindYoon},
	{"びゅ", "ビュ", "byu", KindYoon},
	{"びょ", "ビョ", "byo", KindYoon},
	{"ぴゃ", "ピャ", "pya", KindYoon},
	{"ぴゅ", "ピュ", "pyu", KindYoon},
	{"ぴょ", "ピョ", "pyo", KindYoon},
}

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

func HasKana(s string) bool { return strings.ContainsFunc(s, isKana) }
