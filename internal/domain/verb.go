package domain

import (
	"fmt"
	"slices"
	"strings"
)

type VerbClass int

const (
	VerbGodan VerbClass = iota
	VerbIchidan
	VerbIrregular
)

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

type VerbForm string

const (
	FormMasu        VerbForm = "masu"
	FormTe          VerbForm = "te"
	FormTa          VerbForm = "ta"
	FormNai         VerbForm = "nai"
	FormPotential   VerbForm = "potential"
	FormVolitional  VerbForm = "volitional"
	FormConditional VerbForm = "conditional"
	FormPassive     VerbForm = "passive"
	FormCausative   VerbForm = "causative"
)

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

func (f VerbForm) Default() VerbForm {
	if f.Valid() {
		return f
	}
	return FormMasu
}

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

func HasForm(kanji, kana string, form VerbForm) bool {
	if form != FormPotential {
		return true
	}
	_, missing := noPotential[kanji+"\t"+kana]
	return !missing
}

var verbPoolExtra = map[string]struct{}{
	"要る\tいる":   {},
	"尊ぶ\tとうとぶ": {},
}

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

var verbClassExceptions = map[string]struct{}{
	"帰る\tかえる":         {},
	"気に入る\tきにいる":      {},
	"入る\tはいる":         {},
	"走る\tはしる":         {},
	"切る\tきる":          {},
	"知る\tしる":          {},
	"要る\tいる":          {},
	"限る\tかぎる":         {},
	"減る\tへる":          {},
	"滑る\tすべる":         {},
	"喋る\tしゃべる":        {},
	"蹴る\tける":          {},
	"参る\tまいる":         {},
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

// why: godan nai-row maps う to わ, not あ (買う → 買わない); do not "fix" this apparent asymmetry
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

var godanIrregularTeTa = map[string][2]string{
	"行く\tいく":       {"いって", "いった"},
	"持っていく\tもっていく": {"もっていって", "もっていった"},
	"連れていく\tつれていく": {"つれていって", "つれていった"},
	"問う\tとう":       {"とうて", "とうた"},
}

var godanIrregularMasu = map[string]string{
	"なさる\tなさる":       "なさいます",
	"下さる\tくださる":      "くださいます",
	"くださる\tくださる":     "くださいます",
	"いらっしゃる\tいらっしゃる": "いらっしゃいます",
	"おっしゃる\tおっしゃる":   "おっしゃいます",
	"ござる\tござる":       "ございます",
}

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
	default:
		return conjugateGodan(kanji, kana, form)
	}
}
