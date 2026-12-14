package domain

import (
	"strings"
	"testing"
	"unicode"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name  string
		kanji string
		kana  string
		want  VerbClass
	}{
		{"suru", "する", "する", VerbIrregular},
		{"kuru", "来る", "くる", VerbIrregular},

		// Ordinary ichidan: the heuristic must get these right with no exception-table help.
		{"taberu (e-row)", "食べる", "たべる", VerbIchidan},
		{"miru (i-row)", "見る", "みる", VerbIchidan},
		{"okiru (i-row)", "起きる", "おきる", VerbIchidan},
		{"neru (e-row)", "寝る", "ねる", VerbIchidan},
		{"kiru/wear (i-row, homophone of the godan exception below)", "着る", "きる", VerbIchidan},
		{"kariru (i-row)", "借りる", "かりる", VerbIchidan},
		{"sugiru (i-row)", "過ぎる", "すぎる", VerbIchidan},

		// Ordinary godan: again with no exception-table involvement.
		{"kau (u-row)", "買う", "かう", VerbGodan},
		{"kaku (u-row)", "書く", "かく", VerbGodan},
		{"oyogu (u-row)", "泳ぐ", "およぐ", VerbGodan},
		{"hanasu (u-row)", "話す", "はなす", VerbGodan},
		{"matsu (u-row)", "待つ", "まつ", VerbGodan},
		{"shinu (u-row)", "死ぬ", "しぬ", VerbGodan},
		{"yobu (u-row)", "呼ぶ", "よぶ", VerbGodan},
		{"yomu (u-row)", "読む", "よむ", VerbGodan},
		{"noru (a-row before ru)", "乗る", "のる", VerbGodan},
		{"toru (o-row before ru)", "取る", "とる", VerbGodan},
		{"aru (a-row before ru)", "有る", "ある", VerbGodan},
		{"iku (u-row)", "行く", "いく", VerbGodan},

		// Every verbClassExceptions entry: looks ichidan, is actually godan.
		{"kaeru/return (exception)", "帰る", "かえる", VerbGodan},
		{"hairu (exception)", "入る", "はいる", VerbGodan},
		{"hashiru (exception)", "走る", "はしる", VerbGodan},
		{"kiru/cut (exception, homophone of the ichidan kiru above)", "切る", "きる", VerbGodan},
		{"shiru (exception)", "知る", "しる", VerbGodan},
		{"iru/need (exception)", "要る", "いる", VerbGodan},
		{"kagiru (exception)", "限る", "かぎる", VerbGodan},
		{"heru (exception)", "減る", "へる", VerbGodan},
		{"suberu (exception)", "滑る", "すべる", VerbGodan},
		{"shaberu (exception)", "喋る", "しゃべる", VerbGodan},
		{"keru (exception)", "蹴る", "ける", VerbGodan},
		{"mairu (exception)", "参る", "まいる", VerbGodan},

		// Malformed or short input degrades to Godan rather than panicking.
		{"empty kana", "", "", VerbGodan},
		{"single-rune kana", "る", "る", VerbGodan},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.kanji, tc.kana)
			if got != tc.want {
				t.Fatalf("Classify(%q, %q) = %v, want %v", tc.kanji, tc.kana, got, tc.want)
			}
		})
	}
}

// Guards the exception table against dead entries: every key must look ichidan
// to the naive い/え-row + る heuristic, or the override tests nothing.
func TestClassifyExceptionsOverrideTheNaiveHeuristic(t *testing.T) {
	for key := range verbClassExceptions {
		kanji, kana, ok := cutTab(key)
		if !ok {
			t.Fatalf("malformed verbClassExceptions key %q", key)
		}
		runes := []rune(kana)
		if len(runes) < 2 || runes[len(runes)-1] != 'る' || !isIOrERow(runes[len(runes)-2]) {
			t.Errorf("verbClassExceptions entry %q/%q does not end in an い/え-row + る shape — the naive heuristic would already call it godan, so this override is dead weight", kanji, kana)
		}
		if got := Classify(kanji, kana); got != VerbGodan {
			t.Errorf("Classify(%q, %q) = %v, want VerbGodan (exception table entry)", kanji, kana, got)
		}
	}
}

// Splits a "kanji\tkana" composite key, mirroring strings.Cut without
// importing strings for one call.
func cutTab(s string) (kanji, kana string, ok bool) {
	for i, r := range s {
		if r == '\t' {
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

// Every hand-coded irregularity (行く te/ta, honorific さる masu, 有る nai)
// is asserted individually instead of trusting the general rules to produce it.
func TestConjugate(t *testing.T) {
	cases := []struct {
		name  string
		kanji string
		kana  string
		class VerbClass
		form  VerbForm
		want  string
	}{
		{"suru masu", "する", "する", VerbIrregular, FormMasu, "します"},
		{"suru te", "する", "する", VerbIrregular, FormTe, "して"},
		{"suru ta", "する", "する", VerbIrregular, FormTa, "した"},
		{"suru nai", "する", "する", VerbIrregular, FormNai, "しない"},

		// Nai uses the stem-vowel-shifted こ, not き.
		{"kuru masu", "来る", "くる", VerbIrregular, FormMasu, "きます"},
		{"kuru te", "来る", "くる", VerbIrregular, FormTe, "きて"},
		{"kuru ta", "来る", "くる", VerbIrregular, FormTa, "きた"},
		{"kuru nai", "来る", "くる", VerbIrregular, FormNai, "こない"},

		{"taberu masu", "食べる", "たべる", VerbIchidan, FormMasu, "たべます"},
		{"taberu te", "食べる", "たべる", VerbIchidan, FormTe, "たべて"},
		{"taberu ta", "食べる", "たべる", VerbIchidan, FormTa, "たべた"},
		{"taberu nai", "食べる", "たべる", VerbIchidan, FormNai, "たべない"},

		// 見る: shortest possible ichidan stem, one rune.
		{"miru masu", "見る", "みる", VerbIchidan, FormMasu, "みます"},
		{"miru te", "見る", "みる", VerbIchidan, FormTe, "みて"},
		{"miru ta", "見る", "みる", VerbIchidan, FormTa, "みた"},
		{"miru nai", "見る", "みる", VerbIchidan, FormNai, "みない"},

		// One representative per final-kana row covers every godan suffix-table entry.
		{"kau (u) masu", "買う", "かう", VerbGodan, FormMasu, "かいます"},
		{"kau (u) te", "買う", "かう", VerbGodan, FormTe, "かって"},
		{"kau (u) ta", "買う", "かう", VerbGodan, FormTa, "かった"},
		{"kau (u) nai", "買う", "かう", VerbGodan, FormNai, "かわない"},

		{"kaku (ku) masu", "書く", "かく", VerbGodan, FormMasu, "かきます"},
		{"kaku (ku) te", "書く", "かく", VerbGodan, FormTe, "かいて"},
		{"kaku (ku) ta", "書く", "かく", VerbGodan, FormTa, "かいた"},
		{"kaku (ku) nai", "書く", "かく", VerbGodan, FormNai, "かかない"},

		{"oyogu (gu) masu", "泳ぐ", "およぐ", VerbGodan, FormMasu, "およぎます"},
		{"oyogu (gu) te", "泳ぐ", "およぐ", VerbGodan, FormTe, "およいで"},
		{"oyogu (gu) ta", "泳ぐ", "およぐ", VerbGodan, FormTa, "およいだ"},
		{"oyogu (gu) nai", "泳ぐ", "およぐ", VerbGodan, FormNai, "およがない"},

		{"hanasu (su) masu", "話す", "はなす", VerbGodan, FormMasu, "はなします"},
		{"hanasu (su) te", "話す", "はなす", VerbGodan, FormTe, "はなして"},
		{"hanasu (su) ta", "話す", "はなす", VerbGodan, FormTa, "はなした"},
		{"hanasu (su) nai", "話す", "はなす", VerbGodan, FormNai, "はなさない"},

		{"matsu (tsu) masu", "待つ", "まつ", VerbGodan, FormMasu, "まちます"},
		{"matsu (tsu) te", "待つ", "まつ", VerbGodan, FormTe, "まって"},
		{"matsu (tsu) ta", "待つ", "まつ", VerbGodan, FormTa, "まった"},
		{"matsu (tsu) nai", "待つ", "まつ", VerbGodan, FormNai, "またない"},

		{"shinu (nu) masu", "死ぬ", "しぬ", VerbGodan, FormMasu, "しにます"},
		{"shinu (nu) te", "死ぬ", "しぬ", VerbGodan, FormTe, "しんで"},
		{"shinu (nu) ta", "死ぬ", "しぬ", VerbGodan, FormTa, "しんだ"},
		{"shinu (nu) nai", "死ぬ", "しぬ", VerbGodan, FormNai, "しなない"},

		{"yobu (bu) masu", "呼ぶ", "よぶ", VerbGodan, FormMasu, "よびます"},
		{"yobu (bu) te", "呼ぶ", "よぶ", VerbGodan, FormTe, "よんで"},
		{"yobu (bu) ta", "呼ぶ", "よぶ", VerbGodan, FormTa, "よんだ"},
		{"yobu (bu) nai", "呼ぶ", "よぶ", VerbGodan, FormNai, "よばない"},

		{"yomu (mu) masu", "読む", "よむ", VerbGodan, FormMasu, "よみます"},
		{"yomu (mu) te", "読む", "よむ", VerbGodan, FormTe, "よんで"},
		{"yomu (mu) ta", "読む", "よむ", VerbGodan, FormTa, "よんだ"},
		{"yomu (mu) nai", "読む", "よむ", VerbGodan, FormNai, "よまない"},

		{"noru (ru) masu", "乗る", "のる", VerbGodan, FormMasu, "のります"},
		{"noru (ru) te", "乗る", "のる", VerbGodan, FormTe, "のって"},
		{"noru (ru) ta", "乗る", "のる", VerbGodan, FormTa, "のった"},
		{"noru (ru) nai", "乗る", "のる", VerbGodan, FormNai, "のらない"},

		// Exception verbs conjugated as godan: misclassifying them would teach
		// wrong forms (*かえます instead of かえります).
		{"kaeru (exception) masu", "帰る", "かえる", VerbGodan, FormMasu, "かえります"},
		{"kaeru (exception) te", "帰る", "かえる", VerbGodan, FormTe, "かえって"},
		{"kaeru (exception) ta", "帰る", "かえる", VerbGodan, FormTa, "かえった"},
		{"kaeru (exception) nai", "帰る", "かえる", VerbGodan, FormNai, "かえらない"},

		{"hairu (exception) masu", "入る", "はいる", VerbGodan, FormMasu, "はいります"},
		{"hairu (exception) te", "入る", "はいる", VerbGodan, FormTe, "はいって"},
		{"hairu (exception) ta", "入る", "はいる", VerbGodan, FormTa, "はいった"},
		{"hairu (exception) nai", "入る", "はいる", VerbGodan, FormNai, "はいらない"},

		{"hashiru (exception) masu", "走る", "はしる", VerbGodan, FormMasu, "はしります"},
		{"hashiru (exception) te", "走る", "はしる", VerbGodan, FormTe, "はしって"},
		{"hashiru (exception) ta", "走る", "はしる", VerbGodan, FormTa, "はしった"},
		{"hashiru (exception) nai", "走る", "はしる", VerbGodan, FormNai, "はしらない"},

		{"kiru/cut (exception) masu", "切る", "きる", VerbGodan, FormMasu, "きります"},
		{"kiru/cut (exception) te", "切る", "きる", VerbGodan, FormTe, "きって"},
		{"kiru/cut (exception) ta", "切る", "きる", VerbGodan, FormTa, "きった"},
		{"kiru/cut (exception) nai", "切る", "きる", VerbGodan, FormNai, "きらない"},

		{"shiru (exception) masu", "知る", "しる", VerbGodan, FormMasu, "しります"},
		{"shiru (exception) te", "知る", "しる", VerbGodan, FormTe, "しって"},
		{"shiru (exception) ta", "知る", "しる", VerbGodan, FormTa, "しった"},
		{"shiru (exception) nai", "知る", "しる", VerbGodan, FormNai, "しらない"},

		{"iru/need (exception) masu", "要る", "いる", VerbGodan, FormMasu, "いります"},
		{"iru/need (exception) te", "要る", "いる", VerbGodan, FormTe, "いって"},
		{"iru/need (exception) ta", "要る", "いる", VerbGodan, FormTa, "いった"},
		{"iru/need (exception) nai", "要る", "いる", VerbGodan, FormNai, "いらない"},

		{"kagiru (exception) masu", "限る", "かぎる", VerbGodan, FormMasu, "かぎります"},
		{"kagiru (exception) te", "限る", "かぎる", VerbGodan, FormTe, "かぎって"},
		{"kagiru (exception) ta", "限る", "かぎる", VerbGodan, FormTa, "かぎった"},
		{"kagiru (exception) nai", "限る", "かぎる", VerbGodan, FormNai, "かぎらない"},

		{"heru (exception) masu", "減る", "へる", VerbGodan, FormMasu, "へります"},
		{"heru (exception) te", "減る", "へる", VerbGodan, FormTe, "へって"},
		{"heru (exception) ta", "減る", "へる", VerbGodan, FormTa, "へった"},
		{"heru (exception) nai", "減る", "へる", VerbGodan, FormNai, "へらない"},

		{"suberu (exception) masu", "滑る", "すべる", VerbGodan, FormMasu, "すべります"},
		{"suberu (exception) te", "滑る", "すべる", VerbGodan, FormTe, "すべって"},
		{"suberu (exception) ta", "滑る", "すべる", VerbGodan, FormTa, "すべった"},
		{"suberu (exception) nai", "滑る", "すべる", VerbGodan, FormNai, "すべらない"},

		{"shaberu (exception) masu", "喋る", "しゃべる", VerbGodan, FormMasu, "しゃべります"},
		{"shaberu (exception) te", "喋る", "しゃべる", VerbGodan, FormTe, "しゃべって"},
		{"shaberu (exception) ta", "喋る", "しゃべる", VerbGodan, FormTa, "しゃべった"},
		{"shaberu (exception) nai", "喋る", "しゃべる", VerbGodan, FormNai, "しゃべらない"},

		{"keru (exception) masu", "蹴る", "ける", VerbGodan, FormMasu, "けります"},
		{"keru (exception) te", "蹴る", "ける", VerbGodan, FormTe, "けって"},
		{"keru (exception) ta", "蹴る", "ける", VerbGodan, FormTa, "けった"},
		{"keru (exception) nai", "蹴る", "ける", VerbGodan, FormNai, "けらない"},

		{"mairu (exception) masu", "参る", "まいる", VerbGodan, FormMasu, "まいります"},
		{"mairu (exception) te", "参る", "まいる", VerbGodan, FormTe, "まいって"},
		{"mairu (exception) ta", "参る", "まいる", VerbGodan, FormTa, "まいった"},
		{"mairu (exception) nai", "参る", "まいる", VerbGodan, FormNai, "まいらない"},

		// godanIrregularTeTa: 行く's て/た forms break the regular く rule.
		{"iku te (irregular)", "行く", "いく", VerbGodan, FormTe, "いって"},
		{"iku ta (irregular)", "行く", "いく", VerbGodan, FormTa, "いった"},
		// 行く's masu/nai ARE regular (行きます/行かない) — only て/た are special.
		{"iku masu (regular)", "行く", "いく", VerbGodan, FormMasu, "いきます"},
		{"iku nai (regular)", "行く", "いく", VerbGodan, FormNai, "いかない"},

		// godanIrregularMasu: honorific さる-verbs' い-stem masu form.
		{"nasaru masu (irregular)", "なさる", "なさる", VerbGodan, FormMasu, "なさいます"},
		{"kudasaru masu (irregular)", "下さる", "くださる", VerbGodan, FormMasu, "くださいます"},
		{"irassharu masu (irregular)", "いらっしゃる", "いらっしゃる", VerbGodan, FormMasu, "いらっしゃいます"},
		{"ossharu masu (irregular)", "おっしゃる", "おっしゃる", VerbGodan, FormMasu, "おっしゃいます"},
		{"gozaru masu (irregular)", "ござる", "ござる", VerbGodan, FormMasu, "ございます"},
		// Their て/た/ない forms ARE the regular godan る-row shift.
		{"nasaru te (regular)", "なさる", "なさる", VerbGodan, FormTe, "なさって"},
		{"nasaru ta (regular)", "なさる", "なさる", VerbGodan, FormTa, "なさった"},
		{"nasaru nai (regular)", "なさる", "なさる", VerbGodan, FormNai, "なさらない"},

		// godanIrregularNai: 有る's suppletive negative.
		{"aru nai (irregular)", "有る", "ある", VerbGodan, FormNai, "ない"},
		// 有る's masu/て/た ARE the regular godan る-row shift.
		{"aru masu (regular)", "有る", "ある", VerbGodan, FormMasu, "あります"},
		{"aru te (regular)", "有る", "ある", VerbGodan, FormTe, "あって"},
		{"aru ta (regular)", "有る", "ある", VerbGodan, FormTa, "あった"},

		// Defensive: empty kana degrades to itself rather than panicking.
		{"empty kana masu", "", "", VerbGodan, FormMasu, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Conjugate(tc.kanji, tc.kana, tc.class, tc.form)
			if got != tc.want {
				t.Fatalf("Conjugate(%q, %q, %v, %v) = %q, want %q", tc.kanji, tc.kana, tc.class, tc.form, got, tc.want)
			}
		})
	}
}

// Exercises the Classify→Conjugate seam the way practice.VerbQuiz calls them,
// catching wiring regressions neither function shows alone.
func TestConjugateUsingClassifyEndToEnd(t *testing.T) {
	cases := []struct {
		kanji, kana, wantTe string
	}{
		{"帰る", "かえる", "かえって"},
		{"入る", "はいる", "はいって"},
		{"走る", "はしる", "はしって"},
		{"切る", "きる", "きって"},
		{"知る", "しる", "しって"},
		{"要る", "いる", "いって"},
		{"限る", "かぎる", "かぎって"},
		{"減る", "へる", "へって"},
		{"滑る", "すべる", "すべって"},
		{"喋る", "しゃべる", "しゃべって"},
		{"蹴る", "ける", "けって"},
		{"参る", "まいる", "まいって"},
	}
	for _, tc := range cases {
		t.Run(tc.kanji, func(t *testing.T) {
			class := Classify(tc.kanji, tc.kana)
			if class != VerbGodan {
				t.Fatalf("Classify(%q, %q) = %v, want VerbGodan", tc.kanji, tc.kana, class)
			}
			got := Conjugate(tc.kanji, tc.kana, class, FormTe)
			if got != tc.wantTe {
				t.Fatalf("Conjugate(%q, %q, VerbGodan, FormTe) = %q, want %q", tc.kanji, tc.kana, got, tc.wantTe)
			}
		})
	}
}

// A stale class passed past Classify must fail loudly, never conjugate wrongly.
func TestConjugatePanicsOnClassMismatch(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Conjugate(かく mislabeled as VerbIchidan) did not panic")
		}
	}()
	Conjugate("書く", "かく", VerbIchidan, FormTe)
}

func TestIsVerb(t *testing.T) {
	cases := []struct {
		name string
		w    Word
		want bool
	}{
		{"plain to-prefixed verb", Word{Kanji: "食べる", Kana: "たべる", Simple: "to eat"}, true},
		{"non-verb, no to prefix", Word{Kanji: "水", Kana: "みず", Simple: "water"}, false},
		{"verbPoolExtra override: 要る", Word{Kanji: "要る", Kana: "いる", Simple: "need, must have, be required"}, true},
		{"verbPoolExclude override: それ程", Word{Kanji: "それ程", Kana: "それほど", Simple: "to that extent"}, false},
		{"verbPoolExclude override: 眠い (i-adjective)", Word{Kanji: "眠い", Kana: "ねむい", Simple: "to be sleepy"}, false},
		{"verbPoolExclude override: 放送 (bare suru-noun)", Word{Kanji: "放送", Kana: "ほうそう", Simple: "to broadcast"}, false},
		{"verbPoolExclude override: 丈夫 (na-adjective)", Word{Kanji: "丈夫", Kana: "じょうぶ", Simple: "to be strong, durable"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsVerb(tc.w); got != tc.want {
				t.Fatalf("IsVerb(%+v) = %v, want %v", tc.w, got, tc.want)
			}
		})
	}
}

// 要る must qualify even when the gloss omits a "to " prefix.
func TestIsVerbAgainstPool(t *testing.T) {
	var verbs []Word
	for _, w := range testFixtureWords() {
		if IsVerb(w) {
			verbs = append(verbs, w)
		}
	}
	if len(verbs) == 0 {
		t.Fatal("no verbs found in fixture pool")
	}
	found := false
	for _, w := range verbs {
		if w.Kanji == "要る" && w.Kana == "いる" {
			found = true
			break
		}
	}
	if !found {
		t.Error("要る (いる) missing from the verb pool despite the verbPoolExtra override")
	}
}

// Mirrors WordDirection: an invalid form falls back to FormMasu so a bad
// query never fails the page render.
func TestVerbFormValidAndDefault(t *testing.T) {
	for _, f := range VerbForms {
		if !f.Valid() {
			t.Errorf("VerbForm %q should be valid", f)
		}
		if f.Default() != f {
			t.Errorf("Default() of a valid form %q should be the identity, got %q", f, f.Default())
		}
	}
	if VerbForm("garbage").Valid() {
		t.Error(`VerbForm("garbage") should be invalid`)
	}
	if got := VerbForm("garbage").Default(); got != FormMasu {
		t.Errorf("Default() of an invalid form = %q, want FormMasu", got)
	}
}

// A missing Label() switch case would silently render an empty breadcrumb.
func TestVerbFormAndClassLabelsNonEmpty(t *testing.T) {
	for _, f := range VerbForms {
		if f.Label() == "" {
			t.Errorf("VerbForm %q has an empty Label()", f)
		}
	}
	for _, c := range []VerbClass{VerbGodan, VerbIchidan, VerbIrregular} {
		if c.Label() == "" {
			t.Errorf("VerbClass %v has an empty Label()", c)
		}
	}
}

// One kanji-spelled option among four kana options would be pickable by shape
// alone. The hardcoded irregular tables bypass the kana-driven rules.
func TestConjugateOutputIsKanaOnly(t *testing.T) {
	for _, w := range testFixtureWords() {
		if !IsVerb(w) {
			continue
		}
		class := Classify(w.Kanji, w.Kana)
		for _, form := range VerbForms {
			got := Conjugate(w.Kanji, w.Kana, class, form)
			for _, r := range got {
				if unicode.Is(unicode.Han, r) {
					t.Errorf("Conjugate(%q, %q, %v, %s) = %q, want kana only (contains kanji %q)",
						w.Kanji, w.Kana, class, form, got, string(r))
					break
				}
			}
		}
	}
}

func TestConjugateRealDeckExceptions(t *testing.T) {
	cases := []struct {
		kanji, kana string
		class       VerbClass
		forms       [4]string
	}{
		{"握る", "にぎる", VerbGodan, [4]string{"にぎります", "にぎって", "にぎった", "にぎらない"}},
		{"焦る", "あせる", VerbGodan, [4]string{"あせります", "あせって", "あせった", "あせらない"}},
		{"属する", "ぞくする", VerbIrregular, [4]string{"ぞくします", "ぞくして", "ぞくした", "ぞくしない"}},
		{"擦る", "する", VerbGodan, [4]string{"すります", "すって", "すった", "すらない"}},
		{"刷る", "する", VerbGodan, [4]string{"すります", "すって", "すった", "すらない"}},
		{"掏る", "する", VerbGodan, [4]string{"すります", "すって", "すった", "すらない"}},
		{"擦る", "こする", VerbGodan, [4]string{"こすります", "こすって", "こすった", "こすらない"}},
		{"すする", "すする", VerbGodan, [4]string{"すすります", "すすって", "すすった", "すすらない"}},
		{"得る", "うる", VerbIchidan, [4]string{"えます", "えて", "えた", "えない"}},
		{"やってくる", "やってくる", VerbIrregular, [4]string{"やってきます", "やってきて", "やってきた", "やってこない"}},
		{"ある", "ある", VerbGodan, [4]string{"あります", "あって", "あった", "ない"}},
		{"くださる", "くださる", VerbGodan, [4]string{"くださいます", "くださって", "くださった", "くださらない"}},
		{"問う", "とう", VerbGodan, [4]string{"といます", "とうて", "とうた", "とわない"}},
	}
	for _, tc := range cases {
		t.Run(tc.kanji+"/"+tc.kana, func(t *testing.T) {
			class := Classify(tc.kanji, tc.kana)
			if class != tc.class {
				t.Fatalf("Classify = %v, want %v", class, tc.class)
			}
			for i, form := range []VerbForm{FormMasu, FormTe, FormTa, FormNai} {
				if got := Conjugate(tc.kanji, tc.kana, class, form); got != tc.forms[i] {
					t.Errorf("%s = %q, want %q", form, got, tc.forms[i])
				}
			}
		})
	}
}

func TestClassifyMatchesVerbTags(t *testing.T) {
	for _, w := range testFixtureWords() {
		if !IsVerb(w) {
			continue
		}
		tag, _, ok := strings.Cut(w.Simple, "]")
		if !ok {
			continue
		}
		var want VerbClass
		switch {
		case strings.Contains(tag, "動1"):
			want = VerbGodan
			// These two deck tags disagree with the dictionary's ichidan entries.
			if w.ItemKey() == "報いる\tむくいる" || w.ItemKey() == "通り過ぎる\tとおりすぎる" {
				want = VerbIchidan
			}
		case strings.Contains(tag, "動2"):
			want = VerbIchidan
		case strings.Contains(tag, "動3"):
			want = VerbIrregular
			if w.ItemKey() == "尊ぶ\tとうとぶ" {
				want = VerbGodan
			}
		default:
			continue
		}
		if got := Classify(w.Kanji, w.Kana); got != want {
			t.Errorf("Classify(%q, %q) = %v, want %v from %q", w.Kanji, w.Kana, got, want, tag)
		}
	}
}

func TestIsVerbRejectsBareSuruNouns(t *testing.T) {
	for _, w := range []Word{
		{Kanji: "旅行", Kana: "りょこう", Simple: "[名•自動3]旅行"},
		{Kanji: "学習", Kana: "がくしゅう", Simple: "[名•他動3]學習"},
		{Kanji: "ずるずる", Kana: "ずるずる", Simple: "[副•自動3]拖拉"},
		{Kanji: "一括", Kana: "いっかつ", Simple: "[名•他動3]一括"},
		{Kanji: "invalid", Kana: "", Simple: "to test"},
	} {
		if IsVerb(w) {
			t.Errorf("IsVerb(%+v) accepts a non-dictionary verb", w)
		}
	}
}

func TestConjugateDerivedForms(t *testing.T) {
	cases := []struct {
		kanji, kana string
		want        [5]string // potential, volitional, conditional, passive, causative
	}{
		{"書く", "かく", [5]string{"かける", "かこう", "かけば", "かかれる", "かかせる"}},
		{"買う", "かう", [5]string{"かえる", "かおう", "かえば", "かわれる", "かわせる"}},
		{"泳ぐ", "およぐ", [5]string{"およげる", "およごう", "およげば", "およがれる", "およがせる"}},
		{"話す", "はなす", [5]string{"はなせる", "はなそう", "はなせば", "はなされる", "はなさせる"}},
		{"待つ", "まつ", [5]string{"まてる", "まとう", "まてば", "またれる", "またせる"}},
		{"死ぬ", "しぬ", [5]string{"しねる", "しのう", "しねば", "しなれる", "しなせる"}},
		{"遊ぶ", "あそぶ", [5]string{"あそべる", "あそぼう", "あそべば", "あそばれる", "あそばせる"}},
		{"読む", "よむ", [5]string{"よめる", "よもう", "よめば", "よまれる", "よませる"}},
		{"帰る", "かえる", [5]string{"かえれる", "かえろう", "かえれば", "かえられる", "かえらせる"}},
		{"行く", "いく", [5]string{"いける", "いこう", "いけば", "いかれる", "いかせる"}},
		{"問う", "とう", [5]string{"とえる", "とおう", "とえば", "とわれる", "とわせる"}},
		{"食べる", "たべる", [5]string{"たべられる", "たべよう", "たべれば", "たべられる", "たべさせる"}},
		{"見る", "みる", [5]string{"みられる", "みよう", "みれば", "みられる", "みさせる"}},
		{"得る", "うる", [5]string{"えられる", "えよう", "えれば", "えられる", "えさせる"}},
		{"する", "する", [5]string{"できる", "しよう", "すれば", "される", "させる"}},
		{"勉強する", "べんきょうする", [5]string{"べんきょうできる", "べんきょうしよう", "べんきょうすれば", "べんきょうされる", "べんきょうさせる"}},
		{"来る", "くる", [5]string{"こられる", "こよう", "くれば", "こられる", "こさせる"}},
		{"やってくる", "やってくる", [5]string{"やってこられる", "やってこよう", "やってくれば", "やってこられる", "やってこさせる"}},
	}
	forms := []VerbForm{FormPotential, FormVolitional, FormConditional, FormPassive, FormCausative}
	for _, tc := range cases {
		t.Run(tc.kanji, func(t *testing.T) {
			class := Classify(tc.kanji, tc.kana)
			for i, form := range forms {
				if got := Conjugate(tc.kanji, tc.kana, class, form); got != tc.want[i] {
					t.Errorf("%s = %q, want %q", form, got, tc.want[i])
				}
			}
		})
	}
}

func TestHasForm(t *testing.T) {
	for _, form := range VerbForms {
		if !HasForm("書く", "かく", form) {
			t.Errorf("書く should take %s", form)
		}
	}
	for _, key := range [][2]string{{"ある", "ある"}, {"分かる", "わかる"}, {"できる", "できる"}, {"見える", "みえる"}} {
		if HasForm(key[0], key[1], FormPotential) {
			t.Errorf("%s should have no potential form", key[0])
		}
		if !HasForm(key[0], key[1], FormMasu) {
			t.Errorf("%s should still take ます形", key[0])
		}
	}
}

func TestVerbFormsCoversEveryValidForm(t *testing.T) {
	seen := map[VerbForm]bool{}
	for _, f := range VerbForms {
		if seen[f] {
			t.Errorf("VerbForms lists %q twice", f)
		}
		seen[f] = true
	}
	for _, f := range []VerbForm{FormPotential, FormVolitional, FormConditional, FormPassive, FormCausative} {
		if !seen[f] {
			t.Errorf("VerbForms is missing %q", f)
		}
	}
}

func TestIsVerbEnglishPOSTags(t *testing.T) {
	cases := []struct {
		name string
		w    Word
		want bool
	}{
		{"godan transitive", Word{Kanji: "書く", Kana: "かく", Simple: "[v5・vt] write"}, true},
		{"ichidan intransitive", Word{Kanji: "起きる", Kana: "おきる", Simple: "[v1・vi] get up"}, true},
		{"kuru irregular", Word{Kanji: "来る", Kana: "くる", Simple: "[vk] come"}, true},
		{"suru irregular", Word{Kanji: "愛する", Kana: "あいする", Simple: "[vs-i] love"}, true},
		{"suru noun ending in godan kana rejected", Word{Kanji: "旅行", Kana: "りょこう", Simple: "[n・suru] travel"}, false},
		{"plain noun rejected", Word{Kanji: "本", Kana: "ほん", Simple: "[n] book"}, false},
		{"unlisted non-dictionary ending rejected", Word{Kanji: "勉強", Kana: "べんきょう", Simple: "[n・suru] study"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsVerb(tc.w); got != tc.want {
				t.Errorf("IsVerb(%+v) = %v, want %v", tc.w, got, tc.want)
			}
		})
	}
}
