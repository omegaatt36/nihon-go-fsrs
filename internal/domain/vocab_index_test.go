package domain

import (
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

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
	c := idx.BuildCourse(course.Import{Book: "x", Lessons: []course.FileLesson{
		{Lesson: 1, Words: []course.FileWord{{Target: "私", Reading: "わたし", POS: "代名詞"}, {Target: "ぬえぽ"}}, Examples: []course.FileExample{{Target: "私です。", Meaning: "是我。"}}},
		{Lesson: 2, Words: []course.FileWord{{Target: "学生", Reading: "がくせい"}, {Target: "私", Reading: "わたし"}}},
		{Lesson: 3, Words: []course.FileWord{{Target: "テレビ"}}},
	}})
	if c.Title != "x" || c.CurrentLesson != 1 || c.Lessons[0].Entries[1].ItemKey != "" {
		t.Fatalf("course = %+v, want lesson 1 current and the unknown word unmatched", c)
	}
	if c.Lessons[0].Entries[0].POS != "代名詞" || c.Lessons[0].Examples[0] != (course.Example{Target: "私です。", Meaning: "是我。"}) {
		t.Errorf("lesson 1 = %+v, want pos and examples kept", c.Lessons[0])
	}
	if got, want := c.Keys(2, false, CourseEntryKey), []string{"私\tわたし", "ぬえぽ\tぬえぽ", "学生\tがくせい"}; !slices.Equal(got, want) {
		t.Errorf("Keys(2) = %q, want %q", got, want)
	}
	if got, want := c.Keys(2, true, CourseEntryKey), []string{"学生\tがくせい", "私\tわたし"}; !slices.Equal(got, want) {
		t.Errorf("Keys(2, only) = %q, want %q", got, want)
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
