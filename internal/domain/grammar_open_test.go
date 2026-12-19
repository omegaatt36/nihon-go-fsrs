package domain

import (
	"slices"
	"strings"
	"testing"
)

// openGrammarSamples gives each built-in point one synthetic sentence and the
// form its blank should hold.
var openGrammarSamples = map[string]struct{ ja, blank string }{
	"open-n5-desu":                  {"これは本です。", "です"},
	"open-n5-deshita":               {"昨日は雨でした。", "でした"},
	"open-n5-dewa-arimasen":         {"私は先生じゃありません。", "じゃありません"},
	"open-n5-dewa-arimasen-deshita": {"昨日は休みではありませんでした。", "ではありませんでした"},
	"open-n5-masu":                  {"毎朝パンを食べます。", "ます"},
	"open-n5-masen":                 {"肉は食べません。", "ません"},
	"open-n5-mashita":               {"昨日映画を見ました。", "ました"},
	"open-n5-masen-deshita":         {"今朝は何も食べませんでした。", "ませんでした"},
	"open-n5-mashou":                {"一緒に帰りましょう。", "ましょう"},
	"open-n5-masen-ka":              {"お茶を飲みませんか。", "ませんか"},
	"open-n5-mashou-ka":             {"窓を開けましょうか。", "ましょうか"},
	"open-n5-i-adj-desu":            {"この部屋は広いです。", "いです"},
	"open-n5-i-adj-kunai":           {"今日は寒くないです。", "くないです"},
	"open-n5-i-adj-katta":           {"旅行は楽しかったです。", "かったです"},
	"open-n5-i-adj-kunakatta":       {"試験は難しくなかったです。", "くなかったです"},
	"open-n5-tai":                   {"海へ行きたいです。", "たいです"},
	"open-n5-takunai":               {"今日は働きたくないです。", "たくないです"},
	"open-n5-takatta":               {"もっと寝たかったです。", "たかったです"},
	"open-n5-te-kudasai":            {"名前を書いてください。", "ください"},
	"open-n5-te-imasu":              {"弟は本を読んでいます。", "います"},
	"open-n5-te-mo-ii":              {"ここに座ってもいいですか。", "もいいです"},
	"open-n5-te-wa-ikemasen":        {"ここで泳いではいけません。", "はいけません"},
	"open-n5-te-kara":               {"手を洗ってから、食べます。", "から"},
	"open-n5-naide-kudasai":         {"ここで写真を撮らないでください。", "ないでください"},
	"open-n5-nakute-mo-ii":          {"明日は来なくてもいいです。", "なくてもいいです"},
	"open-n5-nakereba-narimasen":    {"薬を飲まなければなりません。", "なければなりません"},
	"open-n5-ta-koto-ga-aru":        {"富士山に登ったことがあります。", "ことがあります"},
	"open-n5-ta-hou-ga-ii":          {"早く寝たほうがいいです。", "ほうがいいです"},
	"open-n5-arimasu":               {"机の上に本があります。", "あります"},
	"open-n5-imasu":                 {"公園に犬がいます。", "います"},
	"open-n5-hoshii":                {"新しい靴がほしいです。", "ほしいです"},
	"open-n5-suki-jouzu":            {"姉は歌が上手です。", "上手"},
	"open-n5-kara-because":          {"雨ですから、出かけません。", "から"},
	"open-n5-ga-but":                {"高いですが、おいしいです。", "が"},
}

func TestStarterGrammarIsComplete(t *testing.T) {
	if n := len(StarterGrammar); n < 30 || n > 40 {
		t.Fatalf("StarterGrammar has %d points, want 30-40", n)
	}
	og, err := NewOpenGrammar(StarterGrammar, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range og.Points() {
		d := p.Def
		if !strings.HasPrefix(d.Key, "open-n5-") || d.Level != LevelN5 || d.Pattern == "" || len(d.Before) == 0 {
			t.Errorf("%s: want an open-n5- key, level N5, a pattern and a part of speech before the blank", d.Key)
		}
		for _, text := range []GrammarText{d.EN, d.ZH} {
			if text.Title == "" || text.Meaning == "" || text.Connection == "" {
				t.Errorf("%s: explanation %+v leaves a field empty", d.Key, text)
			}
		}
		for _, form := range d.Options {
			if got := len(p.point.Distractors(form)); got < 3 {
				t.Errorf("%s: answer %q leaves %d distractors, want at least 3", d.Key, form, got)
			}
		}
		sample, ok := openGrammarSamples[d.Key]
		if !ok {
			t.Errorf("%s: no sample sentence", d.Key)
			continue
		}
		before, blank, after, ok := p.Blank(sample.ja)
		if !ok || blank != sample.blank || before+blank+after != sample.ja || !p.HasOption(blank) {
			t.Errorf("%s: Blank(%q) = %q, %q, %q, %v; want blank %q among the options", d.Key, sample.ja, before, blank, after, ok, sample.blank)
		}
	}
	if len(openGrammarSamples) != len(StarterGrammar) {
		t.Errorf("%d samples for %d points", len(openGrammarSamples), len(StarterGrammar))
	}
}

func TestOpenGrammarAttachesValidExamples(t *testing.T) {
	sets := []GrammarExampleSet{
		{Key: "open-n5-masu", Examples: []GrammarExample{
			{JA: "毎朝パンを食べます。", EN: "I eat bread every morning.", ZH: "我每天早上吃麵包。", Source: "Tatoeba", License: "CC BY 2.0 FR", ID: 1},
			{JA: "毎朝パンを食べる。", EN: "I eat bread every morning.", ID: 2},
			{JA: "肉を食べます。", ID: 3},
			{JA: "魚を食べます。", ZH: "我吃魚。", ID: 4},
		}},
		{Key: "open-n5-withdrawn", Examples: []GrammarExample{{JA: "これは本です。", EN: "This is a book.", ID: 5}}},
	}
	og, err := NewOpenGrammar(StarterGrammar, sets)
	if err != nil {
		t.Fatal(err)
	}
	en := og.Grammar("en")
	if len(en) != 1 || en[0].ItemKey() != "open-n5-masu" {
		t.Fatalf("Grammar(en) = %+v, want only open-n5-masu", en)
	}
	g := en[0]
	if g.Course != 0 || g.Point.Lesson != 0 || g.Point.Title != "ます (polite present)" || !strings.Contains(g.Point.Note, "ます stem") {
		t.Errorf("point = %+v, want no course or lesson and the English explanation", g.Point)
	}
	got := make([]string, len(g.Examples))
	for i, e := range g.Examples {
		got[i] = e.Meaning
	}
	if want := []string{"I eat bread every morning.", "我吃魚。"}; !slices.Equal(got, want) {
		t.Errorf("English clues = %q, want %q (a Chinese-only sentence falls back)", got, want)
	}
	zh := og.Grammar("zh-TW")[0]
	if zh.Point.Title != "ます（禮貌現在式）" || zh.Examples[0].Meaning != "我每天早上吃麵包。" || zh.Examples[0].Blank != "ます" {
		t.Errorf("zh-TW point = %+v, want the Chinese explanation and clue", zh)
	}
	var nilGrammar *OpenGrammar
	if nilGrammar.Grammar("en") != nil || nilGrammar.Points() != nil {
		t.Error("nil OpenGrammar should have no points")
	}
}

func TestNewOpenGrammarRejectsBadDefs(t *testing.T) {
	good := StarterGrammar[0]
	tests := []struct {
		name string
		def  func(OpenGrammarDef) OpenGrammarDef
	}{
		{"empty key", func(d OpenGrammarDef) OpenGrammarDef { d.Key = " "; return d }},
		{"no options", func(d OpenGrammarDef) OpenGrammarDef { d.Options = nil; return d }},
		{"no title", func(d OpenGrammarDef) OpenGrammarDef { d.ZH.Title = ""; return d }},
		{"no group", func(d OpenGrammarDef) OpenGrammarDef { d.Blanks = []string{"です"}; return d }},
		{"bad skip", func(d OpenGrammarDef) OpenGrammarDef { d.Skip = "("; return d }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewOpenGrammar([]OpenGrammarDef{tt.def(good)}, nil); err == nil {
				t.Error("want an error")
			}
		})
	}
	if _, err := NewOpenGrammar([]OpenGrammarDef{good, good}, nil); err == nil {
		t.Error("duplicate key: want an error")
	}
}
