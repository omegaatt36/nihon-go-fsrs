package domain

import (
	"fmt"
	"slices"
	"strings"
)

// VerbClass categorizes how a Japanese verb conjugates: godan (五段),
// ichidan (一段), or irregular (不規則: する, 来る, and their compounds).
type VerbClass int

const (
	// VerbGodan is the 五段 ("u-verb") pattern: 書く → 書き/書いて/書いた/書かない.
	VerbGodan VerbClass = iota
	// VerbIchidan is the 一段 ("ru-verb") pattern: 食べる → 食べます/食べて/食べた/食べない.
	VerbIchidan
	// VerbIrregular covers する and 来る（くる）, including compound verbs.
	VerbIrregular
)

// Label returns the Japanese grammar-term name for c, shown on the verb
// drill's result so the learner sees why the form conjugated as it did.
func (c VerbClass) Label() string {
	switch c {
	case VerbGodan:
		return "五段動詞"
	case VerbIchidan:
		return "一段動詞"
	case VerbIrregular:
		return "不規則動詞"
	default:
		return ""
	}
}

// VerbForm selects one conjugated form of the drill.
// It is a string so it round-trips through a URL query parameter like domain.Direction.
type VerbForm string

const (
	// FormMasu is the polite non-past form (ます形): 食べます.
	FormMasu VerbForm = "masu"
	// FormTe is the connective form (て形): 食べて.
	FormTe VerbForm = "te"
	// FormTa is the plain past form (た形): 食べた.
	FormTa VerbForm = "ta"
	// FormNai is the plain negative form (ない形): 食べない.
	FormNai VerbForm = "nai"
	// FormPotential is the potential form (可能形): 書ける, 食べられる, できる.
	FormPotential VerbForm = "potential"
	// FormVolitional is the plain volitional form (意向形): 書こう, 食べよう.
	FormVolitional VerbForm = "volitional"
	// FormConditional is the ば conditional (仮定形 + ば): 書けば, 食べれば.
	FormConditional VerbForm = "conditional"
	// FormPassive is the passive form (受身形): 書かれる, 食べられる.
	FormPassive VerbForm = "passive"
	// FormCausative is the causative form (使役形): 書かせる, 食べさせる.
	FormCausative VerbForm = "causative"
)

// VerbForms lists every drill form in teaching order.
var VerbForms = []VerbForm{
	FormMasu, FormTe, FormTa, FormNai,
	FormPotential, FormVolitional, FormConditional, FormPassive, FormCausative,
}

func (f VerbForm) Valid() bool {
	switch f {
	case FormMasu, FormTe, FormTa, FormNai,
		FormPotential, FormVolitional, FormConditional, FormPassive, FormCausative:
		return true
	default:
		return false
	}
}

// Default returns f when valid, FormMasu otherwise, mirroring
// WordDirection.Default() so a bad query never fails the UI.
func (f VerbForm) Default() VerbForm {
	if f.Valid() {
		return f
	}
	return FormMasu
}

// Label returns the Japanese grammar-term breadcrumb text for f, matching
// WordDirection.Label's style.
func (f VerbForm) Label() string {
	switch f {
	case FormMasu:
		return "ます形"
	case FormTe:
		return "て形"
	case FormTa:
		return "た形"
	case FormNai:
		return "ない形"
	case FormPotential:
		return "可能形"
	case FormVolitional:
		return "意向形"
	case FormConditional:
		return "ば形"
	case FormPassive:
		return "受身形"
	case FormCausative:
		return "使役形"
	default:
		return ""
	}
}

// noPotential lists stative verbs that have no potential form in use: they
// already express ability or happen on their own (見える, 分かる).
var noPotential = map[string]struct{}{
	"ある\tある":     {},
	"有る\tある":     {},
	"要る\tいる":     {},
	"分かる\tわかる":   {},
	"わかる\tわかる":   {},
	"できる\tできる":   {},
	"出来る\tできる":   {},
	"見える\tみえる":   {},
	"聞こえる\tきこえる": {},
}

// HasForm reports whether the verb keyed kanji/kana takes form, so the drill
// never asks for a form nobody uses.
func HasForm(kanji, kana string, form VerbForm) bool {
	if form != FormPotential {
		return true
	}
	_, missing := noPotential[kanji+"\t"+kana]
	return !missing
}

// verbPoolExtra preserves dictionary verbs whose gloss or POS tag is unreliable.
var verbPoolExtra = map[string]struct{}{
	"要る\tいる":   {},
	"尊ぶ\tとうとぶ": {}, // The deck incorrectly tags this godan verb as 動3.
}

// verbPoolExclude force-excludes entries whose gloss starts with "to " but
// are not verbs (眠い, 上手, 掃除, 勉強, それ程) — found by a one-off audit.
var verbPoolExclude = map[string]struct{}{
	"それ程\tそれほど":  {},
	"世話\tせわ":     {},
	"御存じ\tごぞんじ":  {},
	"拝見\tはいけん":   {},
	"相談\tそうだん":   {},
	"眠い\tねむい":    {},
	"上手\tじょうず":   {},
	"大好き\tだいすき":  {},
	"好き\tすき":     {},
	"忙しい\tいそがしい": {},
	"掃除\tそうじ":    {},
	"散歩\tさんぽ":    {},
	"欲しい\tほしい":   {},
	"痛い\tいたい":    {},
	"放送\tほうそう":   {},
	"勉強\tべんきょう":  {},
	"丈夫\tじょうぶ":   {},
}

// IsVerb accepts complete dictionary verbs, using the gloss and bracketed POS tags.
// Bare suru nouns are excluded even when their readings end in a godan kana.
func IsVerb(w Word) bool {
	key := w.Kanji + "\t" + w.Kana
	if _, excluded := verbPoolExclude[key]; excluded {
		return false
	}
	if _, extra := verbPoolExtra[key]; extra {
		return true
	}
	if !hasDictionaryFormEnding(w.Kana) {
		return false
	}
	if Classify(w.Kanji, w.Kana) == VerbIrregular {
		return true
	}
	tag, _, _ := strings.Cut(w.Simple, "]")
	if strings.Contains(tag, "動3") {
		// A suru noun's final kana can resemble a godan ending (旅行/りょこう).
		return false
	}
	if hasPOSToken(tag, "suru") && !hasPOSToken(tag, "v1", "v5", "vk", "vs-i") {
		return false
	}
	return strings.HasPrefix(w.Simple, "to ") ||
		strings.Contains(w.Simple, "自動") ||
		strings.Contains(w.Simple, "他動") ||
		hasPOSToken(tag, "動1", "動2", "v1", "v5", "vk", "vs-i")
}

func hasPOSToken(tag string, wants ...string) bool {
	tag = strings.TrimPrefix(tag, "[")
	for tok := range strings.FieldsFuncSeq(tag, func(r rune) bool {
		return r == '・' || r == '•' || r == ',' || r == '/' || r == ' '
	}) {
		if slices.Contains(wants, tok) {
			return true
		}
	}
	return false
}

// hasDictionaryFormEnding reports whether kana ends like a dictionary-form verb: a る final, or any u-row kana.
// Loanword nouns tagged 他動 (オーバー) have no conjugatable ending and must fail here.
func hasDictionaryFormEnding(kana string) bool {
	runes := []rune(kana)
	if len(runes) == 0 {
		return false
	}
	last := runes[len(runes)-1]
	if last == 'る' {
		return len(runes) >= 2
	}
	_, ok := godanMasuRow[last]
	return ok
}

var iRowKana = map[rune]struct{}{
	'い': {}, 'き': {}, 'ぎ': {}, 'し': {}, 'じ': {}, 'ち': {}, 'ぢ': {},
	'に': {}, 'ひ': {}, 'び': {}, 'ぴ': {}, 'み': {}, 'り': {},
}

var eRowKana = map[rune]struct{}{
	'え': {}, 'け': {}, 'げ': {}, 'せ': {}, 'ぜ': {}, 'て': {}, 'で': {},
	'ね': {}, 'へ': {}, 'べ': {}, 'ぺ': {}, 'め': {}, 'れ': {},
}

func isIOrERow(r rune) bool {
	if _, ok := iRowKana[r]; ok {
		return true
	}
	_, ok := eRowKana[r]
	return ok
}

// verbClassExceptions lists look-like-ichidan verbs that are actually godan, keyed by Word.ItemKey()
// because 切る and 着る share the kana きる. Keep this table through deck regeneration, even for entries absent from the deck.
var verbClassExceptions = map[string]struct{}{
	"帰る\tかえる":         {}, // to return home
	"気に入る\tきにいる":      {}, // to like
	"入る\tはいる":         {}, // to enter
	"走る\tはしる":         {}, // to run
	"切る\tきる":          {}, // to cut
	"知る\tしる":          {}, // to know
	"要る\tいる":          {}, // to need
	"限る\tかぎる":         {}, // to limit
	"減る\tへる":          {}, // to decrease
	"滑る\tすべる":         {}, // to slide, to slip
	"喋る\tしゃべる":        {}, // to chat
	"蹴る\tける":          {}, // to kick
	"参る\tまいる":         {}, // to go/come (humble)
	"しくじる\tしくじる":      {},
	"仕切る\tしきる":        {},
	"値切る\tねぎる":        {},
	"寝入る\tねいる":        {},
	"弄る\tいじる":         {},
	"打ち切る\tうちきる":      {},
	"抓る\tつねる":         {},
	"押し切る\tおしきる":      {},
	"振り返る\tふりかえる":     {},
	"断ち切る\tたちきる":      {},
	"毟る\tむしる":         {},
	"漲る\tみなぎる":        {},
	"焦る\tあせる":         {},
	"練る\tねる":          {},
	"罵る\tののしる":        {},
	"耽る\tふける":         {},
	"蘇る\tよみがえる":       {},
	"見入る\tみいる":        {},
	"詰る\tなじる":         {},
	"陥る\tおちいる":        {},
	"静まり返る\tしずまりかえる":  {},
	"かじる\tかじる":        {},
	"ちぎる\tちぎる":        {},
	"ひねる\tひねる":        {},
	"乗り切る\tのりきる":      {},
	"噛み切る\tかみきる":      {},
	"引っ繰り返る\tひっくりかえる": {},
	"張り切る\tはりきる":      {},
	"恐れ入る\tおそれいる":     {},
	"捩る\tねじる":         {},
	"湿る\tしめる":         {},
	"炒る/煎る\tいる":       {},
	"照る\tてる":          {},
	"裏切る\tうらぎる":       {},
	"返る\tかえる":         {},
	"しゃべる\tしゃべる":      {},
	"思い切る\tおもいきる":     {},
	"握る\tにぎる":         {},
	"散る\tちる":          {},
	"横切る\tよこぎる":       {},
	"締め切る\tしめきる":      {},
	"詰め切る\tつめきる":      {},
	"踏み切る\tふみきる":      {},
}

// Classify uses lexical exceptions before applying the い/え-row + る heuristic.
func Classify(kanji, kana string) VerbClass {
	if isSuruVerb(kanji, kana) || kanji == "やってくる" && kana == "やってくる" {
		return VerbIrregular
	}
	if kanji == "得る" && kana == "うる" {
		return VerbIchidan
	}
	if kanji == "来る" && kana == "くる" {
		return VerbIrregular
	}
	// Compounds of 来る written in kana (持ってくる, 連れてくる) conjugate like it.
	if strings.HasSuffix(kana, "てくる") && strings.HasSuffix(kanji, "てくる") {
		return VerbIrregular
	}

	key := kanji + "\t" + kana
	if _, exception := verbClassExceptions[key]; exception {
		return VerbGodan
	}

	runes := []rune(kana)
	if len(runes) >= 2 && runes[len(runes)-1] == 'る' && isIOrERow(runes[len(runes)-2]) {
		return VerbIchidan
	}
	return VerbGodan
}

func isSuruVerb(kanji, kana string) bool {
	if !strings.HasSuffix(kana, "する") {
		return false
	}
	return kanji == "" && kana == "する" || kanji == "する" || kanji == "為る" ||
		kanji != kana && strings.HasSuffix(kanji, "する")
}

// Ichidan potential and passive share られる; the colloquial ら抜き 食べれる is not taught.
var ichidanSuffix = map[VerbForm]string{
	FormMasu:        "ます",
	FormTe:          "て",
	FormTa:          "た",
	FormNai:         "ない",
	FormPotential:   "られる",
	FormVolitional:  "よう",
	FormConditional: "れば",
	FormPassive:     "られる",
	FormCausative:   "させる",
}

var irregularSuru = map[VerbForm]string{
	FormMasu:        "します",
	FormTe:          "して",
	FormTa:          "した",
	FormNai:         "しない",
	FormPotential:   "できる",
	FormVolitional:  "しよう",
	FormConditional: "すれば",
	FormPassive:     "される",
	FormCausative:   "させる",
}

var irregularKuru = map[VerbForm]string{
	FormMasu:        "きます",
	FormTe:          "きて",
	FormTa:          "きた",
	FormNai:         "こない",
	FormPotential:   "こられる",
	FormVolitional:  "こよう",
	FormConditional: "くれば",
	FormPassive:     "こられる",
	FormCausative:   "こさせる",
}

var godanMasuRow = map[rune]rune{
	'う': 'い', 'く': 'き', 'ぐ': 'ぎ', 'す': 'し', 'つ': 'ち',
	'ぬ': 'に', 'ぶ': 'び', 'む': 'み', 'る': 'り',
}

// godanNaiRow maps to the ない-row partner. う becomes わ, not あ
// (買う → 買わない) — do not "fix" this apparent asymmetry.
var godanNaiRow = map[rune]rune{
	'う': 'わ', 'く': 'か', 'ぐ': 'が', 'す': 'さ', 'つ': 'た',
	'ぬ': 'な', 'ぶ': 'ば', 'む': 'ま', 'る': 'ら',
}

var godanERow = map[rune]rune{
	'う': 'え', 'く': 'け', 'ぐ': 'げ', 'す': 'せ', 'つ': 'て',
	'ぬ': 'ね', 'ぶ': 'べ', 'む': 'め', 'る': 'れ',
}

var godanORow = map[rune]rune{
	'う': 'お', 'く': 'こ', 'ぐ': 'ご', 'す': 'そ', 'つ': 'と',
	'ぬ': 'の', 'ぶ': 'ぼ', 'む': 'も', 'る': 'ろ',
}

// godanRowSuffix builds the forms that swap the final kana to another row and add a suffix.
// Passive and causative use the ない row, so 買う gives 買われる/買わせる.
var godanRowSuffix = map[VerbForm]struct {
	row    map[rune]rune
	suffix string
}{
	FormPotential:   {godanERow, "る"},
	FormVolitional:  {godanORow, "う"},
	FormConditional: {godanERow, "ば"},
	FormPassive:     {godanNaiRow, "れる"},
	FormCausative:   {godanNaiRow, "せる"},
}

var godanTeTaSuffix = map[rune][2]string{
	'う': {"って", "った"},
	'つ': {"って", "った"},
	'る': {"って", "った"},
	'ぬ': {"んで", "んだ"},
	'ぶ': {"んで", "んだ"},
	'む': {"んで", "んだ"},
	'く': {"いて", "いた"},
	'ぐ': {"いで", "いだ"},
	'す': {"して", "した"},
}

// godanIrregularTeTa preserves lexical sound changes that differ from the regular rows.
var godanIrregularTeTa = map[string][2]string{
	"行く\tいく":       {"いって", "いった"},
	"持っていく\tもっていく": {"もっていって", "もっていった"},
	"連れていく\tつれていく": {"つれていって", "つれていった"},
	"問う\tとう":       {"とうて", "とうた"},
}

// godanIrregularMasu holds the い-stem of honorific さる verbs (なさる →
// なさいます), which the regular row-swap table gets wrong.
var godanIrregularMasu = map[string]string{
	"なさる\tなさる":       "なさいます",
	"下さる\tくださる":      "くださいます",
	"くださる\tくださる":     "くださいます",
	"いらっしゃる\tいらっしゃる": "いらっしゃいます",
	"おっしゃる\tおっしゃる":   "おっしゃいます",
	"ござる\tござる":       "ございます",
}

// godanIrregularNai holds 有る's suppletive negative ない. The regular
// row-swap would give the wrong *あらない.
var godanIrregularNai = map[string]string{
	"有る\tある": "ない",
	"ある\tある": "ない",
}

func godanSpecialCase(kanji, kana string, form VerbForm) (string, bool) {
	key := kanji + "\t" + kana
	switch form {
	case FormTe:
		if v, ok := godanIrregularTeTa[key]; ok {
			return v[0], true
		}
	case FormTa:
		if v, ok := godanIrregularTeTa[key]; ok {
			return v[1], true
		}
	case FormMasu:
		if v, ok := godanIrregularMasu[key]; ok {
			return v, true
		}
	case FormNai:
		if v, ok := godanIrregularNai[key]; ok {
			return v, true
		}
	}
	return "", false
}

func conjugateGodan(kanji, kana string, form VerbForm) string {
	if s, ok := godanSpecialCase(kanji, kana, form); ok {
		return s
	}

	runes := []rune(kana)
	final := runes[len(runes)-1]
	stem := string(runes[:len(runes)-1])

	switch form {
	case FormMasu:
		row, ok := godanMasuRow[final]
		if !ok {
			return kana
		}
		return stem + string(row) + "ます"
	case FormNai:
		row, ok := godanNaiRow[final]
		if !ok {
			return kana
		}
		return stem + string(row) + "ない"
	case FormTe:
		pair, ok := godanTeTaSuffix[final]
		if !ok {
			return kana
		}
		return stem + pair[0]
	case FormTa:
		pair, ok := godanTeTaSuffix[final]
		if !ok {
			return kana
		}
		return stem + pair[1]
	default:
		rule, ok := godanRowSuffix[form]
		if !ok {
			return kana
		}
		row, ok := rule.row[final]
		if !ok {
			return kana
		}
		return stem + string(row) + rule.suffix
	}
}

// Conjugate returns kana's requested form as a kana string. It panics when
// class differs from Classify(kanji, kana). Empty kana returns unchanged.
func Conjugate(kanji, kana string, class VerbClass, form VerbForm) string {
	if kana == "" {
		return kana
	}
	if want := Classify(kanji, kana); class != want {
		panic(fmt.Sprintf("domain: Conjugate(%q, %q, %v, %v): class does not match Classify's %v", kanji, kana, class, form, want))
	}

	switch class {
	case VerbIrregular:
		if isSuruVerb(kanji, kana) {
			return strings.TrimSuffix(kana, "する") + irregularSuru[form]
		}
		return strings.TrimSuffix(kana, "くる") + irregularKuru[form]
	case VerbIchidan:
		if kanji == "得る" && kana == "うる" {
			return "え" + ichidanSuffix[form]
		}
		runes := []rune(kana)
		stem := string(runes[:len(runes)-1])
		return stem + ichidanSuffix[form]
	default: // VerbGodan
		return conjugateGodan(kanji, kana, form)
	}
}
