package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func testFixtureWords() []Word {
	base := []Word{
		{Kanji: "会う", Kana: "あう", Romaji: "au", Simple: "[自動1]見面", ExampleJP: "駅[えき]で 友達[ともだち]に 会[あ]う。", ExampleEN: "在車站和朋友見面。", Audio: "00000000000000000000000000000001.mp3", Level: LevelN5, Alts: []string{"逢う", "遭う"}, Pitch: []int{1}},
		{Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "[名]水", ExampleJP: "冷たい水を飲む。", ExampleEN: "喝冰水。", Audio: "00000000000000000000000000000002.mp3", Level: LevelN5},
		{Kanji: "本", Kana: "ほん", Romaji: "hon", Simple: "[名]書", ExampleJP: "図書館で本を読む。", ExampleEN: "在圖書館看書。", Level: LevelN5},
		{Kanji: "学生", Kana: "がくせい", Romaji: "gakusei", Simple: "[名]學生", ExampleJP: "私は学生です。", ExampleEN: "我是學生。", Level: LevelN5},
		{Kanji: "先生", Kana: "せんせい", Romaji: "sensei", Simple: "[名]老師", Level: LevelN5},
		{Kanji: "私", Kana: "わたし", Romaji: "watashi", Simple: "[代]我", Level: LevelN5},
		{Kanji: "私", Kana: "わたくし", Romaji: "watakushi", Simple: "[代]我（謙讓語）", Level: LevelN4},
		{Kanji: "テレビ", Kana: "テレビ", Romaji: "terebi", Simple: "[名]電視", Level: LevelN5},
		{Kanji: "かばん", Kana: "かばん", Romaji: "kaban", Simple: "[名]包包", Level: LevelN5},
		{Kanji: "雲", Kana: "くも", Romaji: "kumo", Simple: "[名]雲", Level: LevelN4},
		{Kanji: "教える", Kana: "おしえる", Romaji: "oshieru", Simple: "[他動2]教", Level: LevelN5},
		{Kanji: "行く", Kana: "いく", Romaji: "iku", Simple: "[自動1]去", Level: LevelN5},
		{Kanji: "借りる", Kana: "かりる", Romaji: "kariru", Simple: "[他動2]借入", Level: LevelN5},
		{Kanji: "見る", Kana: "みる", Romaji: "miru", Simple: "[他動2]看", Level: LevelN5},
		{Kanji: "来る", Kana: "くる", Romaji: "kuru", Simple: "[自動3]來", Level: LevelN5},
		{Kanji: "する", Kana: "する", Romaji: "suru", Simple: "[他動3]做", Level: LevelN5},
		{Kanji: "勉強", Kana: "べんきょう", Romaji: "benkyou", Simple: "[名•他動3]學習", Level: LevelN5},
		{Kanji: "いらっしゃる", Kana: "いらっしゃる", Romaji: "irassharu", Simple: "[自動1]來（敬語）", Level: LevelN4},
		{Kanji: "書く", Kana: "かく", Romaji: "kaku", Simple: "[他動1]寫", Level: LevelN5},
		{Kanji: "描く", Kana: "かく", Romaji: "kaku", Simple: "[他動1]畫", Level: LevelN4},
		{Kanji: "欠く", Kana: "かく", Romaji: "kaku", Simple: "[他動1]缺少", Level: LevelN2},
		{Kanji: "要る", Kana: "いる", Romaji: "iru", Simple: "[自動1]需要", Level: LevelN5},
		{Kanji: "上げる", Kana: "あげる", Romaji: "ageru", Simple: "[他動2]給；舉起", Level: LevelN5},
		{Kanji: "揚げる", Kana: "あげる", Romaji: "ageru", Simple: "[他動2]油炸", Level: LevelN3},
		{Kanji: "挙げる", Kana: "あげる", Romaji: "ageru", Simple: "[他動2]列舉", Level: LevelN3},
		{Kanji: "掛ける", Kana: "かける", Romaji: "kakeru", Simple: "[他動2]打（電話）；掛", Level: LevelN5},
		{Kanji: "欠ける", Kana: "かける", Romaji: "kakeru", Simple: "[自動2]缺損", Level: LevelN3},
		{Kanji: "掛かる", Kana: "かかる", Romaji: "kakaru", Simple: "[自動1]花（時間、金錢）", Level: LevelN5},
		{Kanji: "架かる", Kana: "かかる", Romaji: "kakaru", Simple: "[自動1]架設", Level: LevelN2},
		{Kanji: "漫画", Kana: "まんが", Romaji: "manga", Simple: "[名]漫畫", Level: LevelN4},
		{Kanji: "暖かい/温かい", Kana: "あたたかい", Romaji: "atatakai", Simple: "[イ形]溫暖的", Level: LevelN5, Alts: []string{"暖かい", "温かい"}},
		{Kanji: "高い", Kana: "たかい", Romaji: "takai", Simple: "[イ形]高的；貴的", Level: LevelN5},
		{Kanji: "かわいい", Kana: "かわいい", Romaji: "kawaii", Simple: "[イ形]可愛的", Level: LevelN5},
		{Kanji: "いい", Kana: "いい", Romaji: "ii", Simple: "[イ形]好的", Level: LevelN5},
		{Kanji: "静か", Kana: "しずか", Romaji: "shizuka", Simple: "[ナ形]安靜", Level: LevelN5},
		{Kanji: "きれい", Kana: "きれい", Romaji: "kirei", Simple: "[ナ形]漂亮", Level: LevelN5},
		{Kanji: "嫌い", Kana: "きらい", Romaji: "kirai", Simple: "[ナ形]討厭", Level: LevelN5},
		{Kanji: "有名", Kana: "ゆうめい", Romaji: "yuumei", Simple: "[ナ形]有名", Level: LevelN5},
		{Kanji: "報いる", Kana: "むくいる", Romaji: "mukuiru", Simple: "[自動1]報答", Level: LevelN2},
		{Kanji: "尊ぶ", Kana: "とうとぶ", Romaji: "toutobu", Simple: "[他動3]尊敬", Level: LevelN1},
	}
	return MergeVocabulary(base, StarterWords)
}

func testSampleGrammarBook() course.GrammarBookFile {
	return course.GrammarBookFile{
		Book: "Sample Japanese 1",
		Points: []course.GrammarPointDef{
			{
				Key: "sample-01-wa", Lesson: 1, Title: "「は」標出主題", Pattern: "N1 は N2 です",
				Note: "「は」放在主題後面。", Blanks: []string{`(?:私|さん)(は)`}, Options: []string{"は", "も", "の", "を"},
			},
			{
				Key: "sample-01-dewa", Lesson: 1, Title: "否定「ではありません」", Pattern: "N1 は N2 ではありません",
				Note: "「です」的否定。", Blanks: []string{`(ではありません|じゃありません)`},
				Options: []string{"ではありません", "じゃありません", "です", "ですか", "ですね"},
				Alike:   [][]string{{"ではありません", "じゃありません"}},
			},
			{
				Key: "sample-02-kore", Lesson: 2, Title: "これ／それ／あれ", Pattern: "これ／それ／あれ は N です",
				Note: "指示代名詞。", Blanks: []string{`^(これ|それ|あれ)(?:は|が)`},
				Options: []string{"これ", "それ", "あれ", "どれ", "この"},
				Alike:   [][]string{{"それ", "あれ"}},
			},
			{
				Key: "sample-03-koko", Lesson: 3, Title: "ここ／そこ／あそこ／どこ", Pattern: "場所代名詞",
				Note: "指地點的代名詞。", Blanks: []string{`^(ここ|そこ|あそこ)は`, `は(どこ|あそこ)です`},
				Options: []string{"ここ", "そこ", "あそこ", "どこ", "これ"},
				Alike:   [][]string{{"そこ", "あそこ"}},
			},
		},
	}
}

func testSampleCourseJSON() string {
	return `{
  "book": "Sample Japanese 1",
  "lessons": [
    {
      "lesson": 1,
      "title": "第一課",
      "words": [{"ja": "私", "kana": "わたし", "zh": "我"}, {"ja": "学生", "kana": "がくせい", "zh": "學生"}],
      "examples": [
        {"ja": "私は学生です。", "zh": "我是學生。"},
        {"ja": "山田さんは先生です。", "zh": "山田先生是老師。"},
        {"ja": "私は会社員ではありません。", "zh": "我不是公司職員。"},
        {"ja": "山田さんは学生じゃありません。", "zh": "山田先生不是學生。"},
        {"ja": "山田さんは日本の大学の先生です。", "zh": "山田先生是日本大學的老師。"}
      ]
    },
    {
      "lesson": 2,
      "title": "第二課",
      "words": [{"ja": "本", "kana": "ほん", "zh": "書"}],
      "examples": [
        {"ja": "これは本です。", "zh": "這是書。"},
        {"ja": "それは何ですか。", "zh": "那是什麼？"},
        {"ja": "あれは何ですか。", "zh": "那是什麼？"},
        {"ja": "それは雑誌です。", "zh": "那是雜誌。"},
        {"ja": "あれは辞書です。", "zh": "那是字典。"},
        {"ja": "この本は友達がくれた日本語の辞書です。", "zh": "這本書是朋友給我的日文字典。"}
      ]
    },
    {
      "lesson": 3,
      "title": "第三課",
      "words": [{"ja": "学校", "kana": "がっこう", "zh": "學校"}],
      "examples": [
        {"ja": "ここはデパートです。", "zh": "這裡是百貨公司。"},
        {"ja": "そこは受付です。", "zh": "那裡是服務台。"},
        {"ja": "トイレはあそこです。", "zh": "廁所在那裡。"},
        {"ja": "靴の売り場はどこですか。", "zh": "鞋子的賣場在哪裡？"},
        {"ja": "私は友達に写真をもらいました。", "zh": "我從朋友那裡收到照片。"},
        {"ja": "王さんは午前8時から午後4時まで勉強します。", "zh": "王先生從早上8點讀書到下午4點。"},
        {"ja": "私は昨日たまごとお肉を食べませんでした。", "zh": "我昨天沒吃蛋和肉。"}
      ]
    }
  ]
}`
}

func testSampleCourse(idx *VocabIndex) course.Course {
	in, err := course.Parse(strings.NewReader(testSampleCourseJSON()), jpcourse.LessonRules)
	if err != nil {
		panic(err)
	}
	c := idx.BuildCourse(in)
	c.ID = 7
	return c
}
