package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParseCourseWholeBook(t *testing.T) {
	c, err := ParseCourse(strings.NewReader(`{"book":" 課本 ","lessons":[
		{"lesson":2,"words":[{"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"}]},
		{"lesson":1,"title":" 第一課 ","words":[{"ja":" 私 ","kana":"わたし","zh":"我"}],"examples":[{"ja":" 私は学生です。 ","zh":"我是學生。"}]}]}`))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	if c.Book != "課本" || c.Partial || c.Lessons[0].Lesson != 1 || c.Lessons[0].Title != "第一課" || c.Lessons[0].Words[0].JA != "私" {
		t.Errorf("course = %+v, want trimmed and sorted by lesson", c)
	}
	if c.Lessons[0].Examples[0].JA != "私は学生です。" || c.Lessons[1].Words[0].POS != "名詞" {
		t.Errorf("course = %+v, want examples and pos kept", c)
	}
}

func TestParseCourseOneLesson(t *testing.T) {
	c, err := ParseCourse(strings.NewReader(`{"book":"課本","lesson":3,"title":"第三課","words":[{"ja":"テレビ","kana":"テレビ","zh":"電視","pos":"名詞"}],"examples":[{"ja":"テレビを見ます。","zh":"看電視。"}]}`))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	if c.Book != "課本" || !c.Partial || len(c.Lessons) != 1 || c.Lessons[0].Lesson != 3 || c.Lessons[0].Book != "" {
		t.Errorf("course = %+v, want one partial lesson 3 of 課本", c)
	}
}

func TestParseCourseDialogue(t *testing.T) {
	c, err := ParseCourse(strings.NewReader(`{"book":"課本","lesson":1,"title":"","words":[],"dialogue":[
		{"speaker":" A ","ja":" こんにちは。 ","zh":"午安。"},
		{"ja":"こんにちは。"}]}`))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	want := []CourseFileLine{{Speaker: "A", JA: "こんにちは。", ZH: "午安。"}, {JA: "こんにちは。"}}
	if !slices.Equal(c.Lessons[0].Dialogue, want) {
		t.Errorf("dialogue = %+v, want %+v trimmed and in order", c.Lessons[0].Dialogue, want)
	}
	built := (*VocabIndex)(nil).BuildCourse(c)
	if got := built.Lessons[0].Dialogue; len(got) != 2 || got[0] != (CourseLine{Speaker: "A", Target: "こんにちは。", Meaning: "午安。"}) {
		t.Errorf("built dialogue = %+v, want the parsed lines", got)
	}
}

func TestParseCourseLessonArray(t *testing.T) {
	c, err := ParseCourse(strings.NewReader(`[{"book":"課本","lesson":2,"title":"","words":[]},{"book":"課本","lesson":1,"title":"","words":[]}]`))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	if c.Book != "課本" || !c.Partial || c.Lessons[0].Lesson != 1 {
		t.Errorf("course = %+v, want partial lessons sorted", c)
	}
}

func TestParseCourseRejects(t *testing.T) {
	for name, body := range map[string]string{
		"not json":         `book: x`,
		"no book":          `{"book":"","lessons":[{"lesson":1,"words":[]}]}`,
		"lesson no book":   `{"lesson":1,"words":[]}`,
		"no lessons":       `{"book":"x","lessons":[]}`,
		"zero lesson":      `{"book":"x","lessons":[{"lesson":0,"words":[]}]}`,
		"duplicate lesson": `{"book":"x","lessons":[{"lesson":1},{"lesson":1}]}`,
		"empty word":       `{"book":"x","lesson":1,"words":[{"zh":"我"}]}`,
		"empty example":    `{"book":"x","lesson":1,"examples":[{"zh":"我"}]}`,
		"empty dialogue":   `{"book":"x","lesson":1,"dialogue":[{"speaker":"A","zh":"我"}]}`,
		"long speaker":     `{"book":"x","lesson":1,"dialogue":[{"speaker":"` + strings.Repeat("あ", 31) + `","ja":"はい。"}]}`,
		"long dialogue":    `{"book":"x","lesson":1,"dialogue":[` + strings.TrimSuffix(strings.Repeat(`{"ja":"はい。"},`, 101), ",") + `]}`,
		"unknown field":    `{"book":"x","lesson":1,"word":[]}`,
		"old field names":  `{"title":"x","lessons":[{"number":1}]}`,
		"mixed books":      `[{"book":"a","lesson":1},{"book":"b","lesson":2}]`,
		"trailing data":    `{"book":"x","lessons":[{"lesson":1}]} {}`,
	} {
		if _, err := ParseCourse(strings.NewReader(body)); !errors.Is(err, ErrCourseInvalid) {
			t.Errorf("%s: err = %v, want ErrCourseInvalid", name, err)
		}
	}
}

func TestMatchCatalogWord(t *testing.T) {
	idx := NewVocabIndex(testFixtureWords())
	for _, tc := range []struct {
		word, reading, wantKey string
	}{
		{"学生", "がくせい", "学生\tがくせい"},
		{"学生", "", "学生\tがくせい"},
		{"私", "わたし", "私\tわたし"},
		{"私", "わたくし", "私\tわたくし"},
		{"テレビ", "", "テレビ\tテレビ"},
		{"てれび", "", "テレビ\tテレビ"},
		{"", "テレビ", "テレビ\tテレビ"},
		{"私", "", ""},              // two readings, nothing to tell them apart
		{"ぬえぽ", "ぬえぽ", ""},         // not in the list
		{"学生", "せんせい", "学生\tがくせい"}, // a single entry wins over a wrong reading
	} {
		w, ok := idx.MatchCatalogWord(tc.word, tc.reading)
		got := ""
		if ok {
			got = w.ItemKey()
		}
		if got != tc.wantKey {
			t.Errorf("MatchCatalogWord(%q, %q) = %q, want %q", tc.word, tc.reading, got, tc.wantKey)
		}
	}
}

func TestMatchCatalogWordSkipsAmbiguousReadings(t *testing.T) {
	idx := NewVocabIndex(testFixtureWords())
	// かく is 書く, 描く, 欠く and more: a kana-only word must not pick one.
	if w, ok := idx.MatchCatalogWord("かく", "かく"); ok {
		t.Errorf("MatchCatalogWord(かく) = %q, want no match", w.ItemKey())
	}
}

func TestBuildCourseAndKeys(t *testing.T) {
	idx := NewVocabIndex(testFixtureWords())
	c := idx.BuildCourse(CourseImport{Book: "x", Lessons: []CourseFileLesson{
		{Lesson: 1, Words: []CourseFileWord{{JA: "私", Kana: "わたし", POS: "代名詞"}, {JA: "ぬえぽ"}}, Examples: []CourseFileExample{{JA: "私です。", ZH: "是我。"}}},
		{Lesson: 2, Words: []CourseFileWord{{JA: "学生", Kana: "がくせい"}, {JA: "私", Kana: "わたし"}}},
		{Lesson: 3, Words: []CourseFileWord{{JA: "テレビ"}}},
	}})
	if c.Title != "x" || c.CurrentLesson != 1 || c.Lessons[0].Entries[1].ItemKey != "" {
		t.Fatalf("course = %+v, want lesson 1 current and the unknown word unmatched", c)
	}
	if c.Lessons[0].Entries[0].POS != "代名詞" || c.Lessons[0].Examples[0] != (CourseExample{Target: "私です。", Meaning: "是我。"}) {
		t.Errorf("lesson 1 = %+v, want pos and examples kept", c.Lessons[0])
	}
	if got, want := c.CourseKeys(2, false), []string{"私\tわたし", "ぬえぽ\tぬえぽ", "学生\tがくせい"}; !slices.Equal(got, want) {
		t.Errorf("CourseKeys(2) = %q, want %q", got, want)
	}
	if got, want := c.CourseKeys(2, true), []string{"学生\tがくせい", "私\tわたし"}; !slices.Equal(got, want) {
		t.Errorf("CourseKeys(2, only) = %q, want %q", got, want)
	}
}

func TestMatchCourseWordMasuForm(t *testing.T) {
	idx := NewVocabIndex(testFixtureWords())
	for _, tc := range []struct {
		ja, kana, pos, wantKey string
	}{
		{"教えます", "おしえます", "動詞II", "教える\tおしえる"},
		{"行きます", "いきます", "動詞I", "行く\tいく"},
		{"借ります", "かります", "動詞II", "借りる\tかりる"},
		{"見ます", "みます", "動詞II", "見る\tみる"},
		{"来ます", "きます", "動詞III", "来る\tくる"},
		{"します", "します", "動詞III", "する\tする"},
		{"勉強します", "べんきょうします", "動詞III*", "勉強\tべんきょう"},
		{"貼ります", "はります", "動詞I 他動詞", "貼る\tはる"},
		{"話します", "はなします", "動詞I", "話す\tはなす"},
		{"つれてきます", "つれてきます", "動詞", "連れてくる\tつれてくる"},
		{"いらっしゃいます", "いらっしゃいます", "動詞I", "いらっしゃる\tいらっしゃる"},
		{"気に入ります", "きにいります", "動詞I", "気に入る\tきにいる"},
		{"私", "わたし", "代名詞", "私\tわたし"},
	} {
		w, ok := idx.MatchCourseWord(tc.ja, tc.kana, tc.pos, "")
		got := ""
		if ok {
			got = w.ItemKey()
		}
		if got != tc.wantKey {
			t.Errorf("MatchCourseWord(%q, %q, %q) = %q, want %q", tc.ja, tc.kana, tc.pos, got, tc.wantKey)
		}
	}
}

func TestMatchCatalogWordReadingNeedsSameKanji(t *testing.T) {
	idx := NewVocabIndex(testFixtureWords())
	// 蜘蛛 is not in the list and くも belongs only to 雲: a different kanji
	// must not match on the reading alone. A word the list writes in kana may.
	if w, ok := idx.MatchCatalogWord("蜘蛛", "くも"); ok {
		t.Errorf("MatchCatalogWord(蜘蛛) = %q, want no match", w.ItemKey())
	}
	if w, ok := idx.MatchCatalogWord("鞄", "かばん"); !ok || w.Kanji != "かばん" {
		t.Errorf("MatchCatalogWord(鞄) = %q, %v, want かばん", w.ItemKey(), ok)
	}
}

func TestMatchCourseWordNotation(t *testing.T) {
	idx := NewVocabIndex(testFixtureWords())
	for _, tc := range []struct {
		ja, kana, pos, wantKey string
	}{
		{"きれい（な）", "きれい（な）", "な形容詞", "きれい\tきれい"},
		{"静か（な）", "しずか（な）", "な形容詞", "静か\tしずか"},
		{"いい／よい", "いい／よい", "い形容詞", "いい\tいい"},
		{"暖かい／温かい", "あたたかい", "い形容詞", "暖かい/温かい\tあたたかい"},
		{"漫画", "まんが／マンガ", "名詞", "漫画\tまんが"},
		{"〜人", "〜じん", "名詞", ""},
	} {
		w, ok := idx.MatchCourseWord(tc.ja, tc.kana, tc.pos, "")
		got := ""
		if ok {
			got = w.ItemKey()
		}
		if got != tc.wantKey {
			t.Errorf("MatchCourseWord(%q, %q, %q) = %q, want %q", tc.ja, tc.kana, tc.pos, got, tc.wantKey)
		}
	}
}

func TestMatchCourseWordByMeaning(t *testing.T) {
	idx := NewVocabIndex(testFixtureWords())
	for _, tc := range []struct {
		ja, kana, pos, zh, wantKey string
	}{
		{"あげます", "あげます", "動詞II", "給", "上げる\tあげる"},
		{"かけます", "かけます", "動詞II", "打（電話）", "掛ける\tかける"},
		{"かかります", "かかります", "動詞I", "花（時間、金錢）", "掛かる\tかかる"},
		{"あげます", "あげます", "動詞II", "", ""},   // no gloss to tell them apart
		{"あげます", "あげます", "動詞II", "跳舞", ""}, // no candidate shares a character
	} {
		w, ok := idx.MatchCourseWord(tc.ja, tc.kana, tc.pos, tc.zh)
		got := ""
		if ok {
			got = w.ItemKey()
		}
		if got != tc.wantKey {
			t.Errorf("MatchCourseWord(%q, %q, %q, %q) = %q, want %q", tc.ja, tc.kana, tc.pos, tc.zh, got, tc.wantKey)
		}
	}
}

func TestMergeVocabularyStarterWords(t *testing.T) {
	seen := map[string]bool{}
	for _, w := range StarterWords {
		if seen[w.ItemKey()] {
			t.Errorf("starter word %q duplicates an entry", w.ItemKey())
		}
		seen[w.ItemKey()] = true
		if w.Kanji == "" || w.Kana == "" || !w.Level.Valid() || !strings.HasPrefix(w.Simple, "[") {
			t.Errorf("starter word %+v needs kanji, kana, a level and a [tag] gloss", w)
		}
	}
	primary := []Word{{Kanji: "食べる", Kana: "たべる", Audio: "custom.mp3", Level: LevelN5}}
	merged := MergeVocabulary(primary, StarterWords)
	if len(merged) != len(StarterWords) {
		t.Fatalf("len(merged) = %d, want %d (duplicate should not be added)", len(merged), len(StarterWords))
	}
	if merged[0].Audio != "custom.mp3" {
		t.Errorf("merged[0].Audio = %q, want custom.mp3 (primary must win)", merged[0].Audio)
	}
}

func TestExtraVerbsConjugate(t *testing.T) {
	for _, tc := range []struct{ kanji, kana, masu, te string }{
		{"食べる", "たべる", "たべます", "たべて"},
		{"飲む", "のむ", "のみます", "のんで"},
		{"入る", "はいる", "はいります", "はいって"},
		{"気に入る", "きにいる", "きにいります", "きにいって"},
		{"持っていく", "もっていく", "もっていきます", "もっていって"},
		{"連れてくる", "つれてくる", "つれてきます", "つれてきて"},
		{"やってくる", "やってくる", "やってきます", "やってきて"},
	} {
		w := Word{Kanji: tc.kanji, Kana: tc.kana}
		class := Classify(w.Kanji, w.Kana)
		if got := Conjugate(w.Kanji, w.Kana, class, FormMasu); got != tc.masu {
			t.Errorf("%s ます form = %q, want %q", tc.kanji, got, tc.masu)
		}
		if got := Conjugate(w.Kanji, w.Kana, class, FormTe); got != tc.te {
			t.Errorf("%s て form = %q, want %q", tc.kanji, got, tc.te)
		}
	}
}

func TestCourseSentences(t *testing.T) {
	c := Course{ID: 7, Lessons: []CourseLesson{
		{Number: 1, Examples: []CourseExample{{Target: "私は学生です。", Meaning: "我是學生。"}, {Target: "はい。", Meaning: ""}, {Target: " 私は学生です。 ", Meaning: "重複"}}},
		{Number: 2, Examples: []CourseExample{{Target: "これは本です。", Meaning: "這是書。"}}},
		{Number: 3, Examples: []CourseExample{{Target: "あれは雑誌です。", Meaning: "那是雜誌。"}}},
	}}
	got := c.Sentences(2, false)
	want := []CourseSentence{
		{Target: "私は学生です。", Meaning: "我是學生。", Course: 7, Lesson: 1},
		{Target: "これは本です。", Meaning: "這是書。", Course: 7, Lesson: 2},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Sentences(2) = %v, want %v", got, want)
	}
	if got := c.Sentences(3, true); len(got) != 1 || got[0].ItemKey() != "あれは雑誌です。" {
		t.Errorf("Sentences(3, only) = %v, want lesson 3's sentence", got)
	}
}
