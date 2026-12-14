// Package testutil provides deterministic, original Japanese learning fixtures
// for unit and integration tests without relying on external datasets.
package testutil

import (
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Words returns an original vocabulary slice spanning N5-N1 plus all
// domain.StarterWords, with unique (Kanji, Kana) keys, audio-bearing N5
// entries, alternate spellings, pitch accents, ruby examples, and verbs/adjectives.
func Words() []domain.Word {
	base := []domain.Word{
		{
			Kanji: "会う", Kana: "あう", Romaji: "au", Simple: "[自動1]見面",
			English: "to meet", ExampleJP: "駅[えき]で 友達[ともだち]に 会[あ]う。", ExampleEN: "在車站和朋友見面。",
			Audio: "00000000000000000000000000000001.mp3", Level: domain.LevelN5,
			Alts: []string{"逢う", "遭う"}, Pitch: []int{1},
		},
		{Kanji: "尊ぶ", Kana: "とうとぶ", Romaji: "toutobu", Simple: "[他動3]尊敬", Level: domain.LevelN1, Pitch: []int{3}},
		{
			Kanji: "水", Kana: "みず", Romaji: "mizu", Simple: "[名]水",
			English: "water", ExampleJP: "冷たい水を飲む。", ExampleEN: "喝冰水。",
			Audio: "00000000000000000000000000000002.mp3", Level: domain.LevelN5, Pitch: []int{0},
		},
		{
			Kanji: "本", Kana: "ほん", Romaji: "hon", Simple: "[名]書",
			English: "book", ExampleJP: "図書館で本を読む。", ExampleEN: "在圖書館看書。",
			Audio: "00000000000000000000000000000003.mp3", Level: domain.LevelN5, Pitch: []int{1},
		},
		{
			Kanji: "学生", Kana: "がくせい", Romaji: "gakusei", Simple: "[名]學生",
			English: "student", ExampleJP: "私は学生です。", ExampleEN: "我是學生。",
			Audio: "00000000000000000000000000000004.mp3", Level: domain.LevelN5, Pitch: []int{0},
		},
		{
			Kanji: "先生", Kana: "せんせい", Romaji: "sensei", Simple: "[名]老師",
			English: "teacher", ExampleJP: "山田さんは先生です。", ExampleEN: "山田先生是老師。",
			Audio: "00000000000000000000000000000005.mp3", Level: domain.LevelN5, Pitch: []int{3},
		},
		{
			Kanji: "私", Kana: "わたし", Romaji: "watashi", Simple: "[代]我",
			English: "I, me", ExampleJP: "私の名前は王です。", ExampleEN: "我的名字是王。",
			Audio: "00000000000000000000000000000006.mp3", Level: domain.LevelN5, Pitch: []int{0},
		},
		{
			Kanji: "私", Kana: "わたくし", Romaji: "watakushi", Simple: "[代]我（謙讓語）",
			English: "I (formal)", Level: domain.LevelN4, Pitch: []int{0},
		},
		{
			Kanji: "テレビ", Kana: "テレビ", Romaji: "terebi", Simple: "[名]電視",
			English: "television", ExampleJP: "部屋でテレビを見る。", ExampleEN: "在房間看電視。",
			Audio: "00000000000000000000000000000007.mp3", Level: domain.LevelN5, Pitch: []int{1},
		},
		{
			Kanji: "雑誌", Kana: "ざっし", Romaji: "zasshi", Simple: "[名]雜誌",
			English: "magazine", Level: domain.LevelN5, Pitch: []int{0},
		},
		{
			Kanji: "辞書", Kana: "じしょ", Romaji: "jisho", Simple: "[名]字典",
			English: "dictionary", Level: domain.LevelN5, Pitch: []int{1},
		},
		{
			Kanji: "新聞", Kana: "しんぶん", Romaji: "shinbun", Simple: "[名]報紙",
			English: "newspaper", ExampleJP: "父は朝新聞を読む。", ExampleEN: "爸爸早上看報紙。",
			Level: domain.LevelN5, Pitch: []int{0},
		},
		{
			Kanji: "学校", Kana: "がっこう", Romaji: "gakkou", Simple: "[名]學校",
			English: "school", ExampleJP: "自転車で学校へ行く。", ExampleEN: "騎腳踏車去學校。",
			Level: domain.LevelN5, Pitch: []int{0},
		},
		{
			Kanji: "かばん", Kana: "かばん", Romaji: "kaban", Simple: "[名]包包",
			English: "bag", Level: domain.LevelN5, Pitch: []int{0},
		},
		{
			Kanji: "わかる", Kana: "わかる", Romaji: "wakaru", Simple: "[自動1]懂，明白",
			English: "to understand", Level: domain.LevelN5, Pitch: []int{2},
		},
		{
			Kanji: "ぜんぜん", Kana: "ぜんぜん", Romaji: "zenzen", Simple: "[副]完全不",
			English: "not at all", Level: domain.LevelN4, Pitch: []int{0},
		},
		// Verbs across classes and levels (including okurigana shared suffixes)
		{Kanji: "書く", Kana: "かく", Romaji: "kaku", Simple: "[他動1]寫", Audio: "00000000000000000000000000000008.mp3", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "聞く", Kana: "きく", Romaji: "kiku", Simple: "[他動1]聽；問", Audio: "00000000000000000000000000000009.mp3", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "歩く", Kana: "あるく", Romaji: "aruku", Simple: "[自動1]走", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "着く", Kana: "つく", Romaji: "tsuku", Simple: "[自動1]抵達", Level: domain.LevelN4, Pitch: []int{1}},
		{Kanji: "泣く", Kana: "なく", Romaji: "naku", Simple: "[自動1]哭", Level: domain.LevelN4, Pitch: []int{0}},
		{Kanji: "読む", Kana: "よむ", Romaji: "yomu", Simple: "[他動1]讀", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "休む", Kana: "やすむ", Romaji: "yasumu", Simple: "[自動1]休息", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "住む", Kana: "すむ", Romaji: "sumu", Simple: "[自動1]居住", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "頼む", Kana: "たのむ", Romaji: "tanomu", Simple: "[他動1]拜託", Level: domain.LevelN4, Pitch: []int{2}},
		{Kanji: "行く", Kana: "いく", Romaji: "iku", Simple: "[自動1]去", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "行く", Kana: "ゆく", Romaji: "yuku", Simple: "[自動1]前往", Level: domain.LevelN3, Pitch: []int{0}},
		{Kanji: "見る", Kana: "みる", Romaji: "miru", Simple: "[他動2]看", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "起きる", Kana: "おきる", Romaji: "okiru", Simple: "[自動2]起床", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "寝る", Kana: "ねる", Romaji: "neru", Simple: "[自動2]睡覺", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "教える", Kana: "おしえる", Romaji: "oshieru", Simple: "[他動2]教", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "借りる", Kana: "かりる", Romaji: "kariru", Simple: "[他動2]借入", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "貸す", Kana: "かす", Romaji: "kasu", Simple: "[他動1]借出", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "出す", Kana: "だす", Romaji: "dasu", Simple: "[他動1]拿出", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "消す", Kana: "けす", Romaji: "kesu", Simple: "[他動1]關掉；擦掉", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "返す", Kana: "かえす", Romaji: "kaesu", Simple: "[他動1]歸還", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "押す", Kana: "おす", Romaji: "osu", Simple: "[他動1]推；按", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "来る", Kana: "くる", Romaji: "kuru", Simple: "[自動3]來", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "する", Kana: "する", Romaji: "suru", Simple: "[他動3]做", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "帰る", Kana: "かえる", Romaji: "kaeru", Simple: "[自動1]回家", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "勉強", Kana: "べんきょう", Romaji: "benkyou", Simple: "[名•他動3]學習", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "要る", Kana: "いる", Romaji: "iru", Simple: "[自動1]需要", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "いらっしゃる", Kana: "いらっしゃる", Romaji: "irassharu", Simple: "[自動1]來（敬語）", Level: domain.LevelN4, Pitch: []int{4}},
		{Kanji: "上げる", Kana: "あげる", Romaji: "ageru", Simple: "[他動2]給；舉起", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "揚げる", Kana: "あげる", Romaji: "ageru", Simple: "[他動2]油炸", Level: domain.LevelN3, Pitch: []int{0}},
		{Kanji: "挙げる", Kana: "あげる", Romaji: "ageru", Simple: "[他動2]列舉", Level: domain.LevelN3, Pitch: []int{0}},
		{Kanji: "掛ける", Kana: "かける", Romaji: "kakeru", Simple: "[他動2]打（電話）；掛", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "欠ける", Kana: "かける", Romaji: "kakeru", Simple: "[自動2]缺損", Level: domain.LevelN3, Pitch: []int{0}},
		{Kanji: "掛かる", Kana: "かかる", Romaji: "kakaru", Simple: "[自動1]花（時間、金錢）", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "架かる", Kana: "かかる", Romaji: "kakaru", Simple: "[自動1]架設", Level: domain.LevelN2, Pitch: []int{2}},
		{Kanji: "描く", Kana: "かく", Romaji: "kaku", Simple: "[他動1]畫", Level: domain.LevelN4, Pitch: []int{1}},
		{Kanji: "欠く", Kana: "かく", Romaji: "kaku", Simple: "[他動1]缺少", Level: domain.LevelN2, Pitch: []int{1}},
		{Kanji: "雲", Kana: "くも", Romaji: "kumo", Simple: "[名]雲", Level: domain.LevelN4, Pitch: []int{1}},
		{Kanji: "漫画", Kana: "まんが", Romaji: "manga", Simple: "[名]漫畫", Level: domain.LevelN4, Pitch: []int{0}},
		{Kanji: "暖かい/温かい", Kana: "あたたかい", Romaji: "atatakai", Simple: "[イ形]溫暖的", Level: domain.LevelN5, Alts: []string{"暖かい", "温かい"}, Pitch: []int{4}},
		// Adjectives across N5 and N4
		{Kanji: "高い", Kana: "たかい", Romaji: "takai", Simple: "[イ形]高的；貴的", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "かわいい", Kana: "かわいい", Romaji: "kawaii", Simple: "[イ形]可愛的", Level: domain.LevelN5, Pitch: []int{3}},
		{Kanji: "いい", Kana: "いい", Romaji: "ii", Simple: "[イ形]好的", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "新しい", Kana: "あたらしい", Romaji: "atarashii", Simple: "[イ形]新的", Level: domain.LevelN5, Pitch: []int{4}},
		{Kanji: "古い", Kana: "ふるい", Romaji: "furui", Simple: "[イ形]舊的", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "安い", Kana: "やすい", Romaji: "yasui", Simple: "[イ形]便宜的", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "白い", Kana: "しろい", Romaji: "shiroi", Simple: "[イ形]白色的", Level: domain.LevelN5, Pitch: []int{2}},
		{Kanji: "静か", Kana: "しずか", Romaji: "shizuka", Simple: "[ナ形]安靜", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "きれい", Kana: "きれい", Romaji: "kirei", Simple: "[ナ形]漂亮", Level: domain.LevelN5, Pitch: []int{1}},
		{Kanji: "嫌い", Kana: "きらい", Romaji: "kirai", Simple: "[ナ形]討厭", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "有名", Kana: "ゆうめい", Romaji: "yuumei", Simple: "[ナ形]有名", Level: domain.LevelN5, Pitch: []int{0}},
		{Kanji: "便利", Kana: "べんり", Romaji: "benri", Simple: "[ナ形]方便", Level: domain.LevelN4, Pitch: []int{1}},
		{Kanji: "複雑", Kana: "ふくざつ", Romaji: "fukuzatsu", Simple: "[ナ形]複雜", Level: domain.LevelN3, Pitch: []int{0}},
		{Kanji: "適当", Kana: "てきとう", Romaji: "tekitou", Simple: "[ナ形]適當", Level: domain.LevelN2, Pitch: []int{0}},
		{Kanji: "報いる", Kana: "むくいる", Romaji: "mukuiru", Simple: "[自動1]報答", Level: domain.LevelN2, Pitch: []int{3}},
	}

	// Generate 60 unique N1 words containing "あ" so paginated browse tests
	// exercise multi-page N1 queries deterministically.
	syllables := []rune{'か', 'さ', 'た', 'な', 'は', 'ま', 'や', 'ら'}
	for i := range 60 {
		a := syllables[i/len(syllables)]
		b := syllables[i%len(syllables)]
		kana := fmt.Sprintf("あ%c%c", a, b)
		base = append(base, domain.Word{
			Kanji:   fmt.Sprintf("試語%c%c", a, b),
			Kana:    kana,
			Romaji:  fmt.Sprintf("a-%d", i),
			Simple:  fmt.Sprintf("[名]測試詞彙%d", i+1),
			English: fmt.Sprintf("test term %d", i+1),
			Level:   domain.LevelN1,
		})
	}

	return domain.MergeVocabulary(base, domain.StarterWords)
}

// Particles returns original particle fill-in-the-blank fixture sentences linked
// to Words().
func Particles() []domain.ParticleSentence {
	return []domain.ParticleSentence{
		{Key: "水\tみず", Level: domain.LevelN5, Prefix: "冷たい水", Answer: "を", Suffix: "飲む。", Translation: "喝冰水。"},
		{Key: "本\tほん", Level: domain.LevelN5, Prefix: "図書館", Answer: "で", Suffix: "本を読む。", Translation: "在圖書館看書。"},
		{Key: "学生\tがくせい", Level: domain.LevelN5, Prefix: "私", Answer: "は", Suffix: "学生です。", Translation: "我是學生。"},
		{Key: "学校\tがっこう", Level: domain.LevelN5, Prefix: "自転車で学校", Answer: "へ", Suffix: "行く。", Translation: "騎腳踏車去學校。"},
		{Key: "テレビ\tテレビ", Level: domain.LevelN5, Prefix: "部屋", Answer: "で", Suffix: "テレビを見る。", Translation: "在房間看電視。"},
		{Key: "私\tわたし", Level: domain.LevelN5, Prefix: "私", Answer: "の", Suffix: "名前は王です。", Translation: "我的名字是王。"},
	}
}

// Cloze returns original headword-cloze fixture sentences linked to Words().
func Cloze() []domain.ClozeSentence {
	return []domain.ClozeSentence{
		{Key: "本\tほん", Level: domain.LevelN5, Prefix: "図書館で", Answer: "本", Suffix: "を読む。", KanjiBlank: true, Translation: "在圖書館看書。"},
		{Key: "学生\tがくせい", Level: domain.LevelN5, Prefix: "私は", Answer: "学生", Suffix: "です。", KanjiBlank: true, Translation: "我是學生。"},
		{Key: "先生\tせんせい", Level: domain.LevelN5, Prefix: "山田さんは", Answer: "先生", Suffix: "です。", KanjiBlank: true, Translation: "山田先生是老師。"},
		{Key: "テレビ\tテレビ", Level: domain.LevelN5, Prefix: "部屋で", Answer: "テレビ", Suffix: "を見る。", KanjiBlank: true, Translation: "在房間看電視。"},
		{Key: "新聞\tしんぶん", Level: domain.LevelN5, Prefix: "父は朝", Answer: "新聞", Suffix: "を読む。", KanjiBlank: true, Translation: "爸爸早上看報紙。"},
		{Key: "学校\tがっこう", Level: domain.LevelN5, Prefix: "自転車で", Answer: "学校", Suffix: "へ行く。", KanjiBlank: true, Translation: "騎腳踏車去學校。"},
	}
}

// KanaAudio returns a synthetic clip map covering every kana in domain.All.
func KanaAudio() map[string]string {
	m := make(map[string]string, len(domain.All))
	for i, k := range domain.All {
		m[k.Hiragana] = fmt.Sprintf("%032x.mp3", i+1)
	}
	return m
}

// SampleGrammarBook returns an original grammar book definition matching
// SampleCourseJSON.
func SampleGrammarBook() domain.GrammarBookFile {
	return domain.GrammarBookFile{
		Book: "Sample Japanese 1",
		Points: []domain.GrammarPointDef{
			{
				Key:     "sample-01-wa",
				Lesson:  1,
				Title:   "「は」標出主題",
				Pattern: "N1 は N2 です",
				Note:    "「は」放在主題後面，讀作 wa。",
				Blanks:  []string{`(?:私|さん)(は)`},
				Options: []string{"は", "も", "の", "を"},
			},
			{
				Key:     "sample-01-dewa",
				Lesson:  1,
				Title:   "否定「ではありません」",
				Pattern: "N1 は N2 ではありません",
				Note:    "「です」的否定是「ではありません」或口語「じゃありません」。",
				Blanks:  []string{`(ではありません|じゃありません)`},
				Options: []string{"ではありません", "じゃありません", "です", "ですか", "ですね"},
				Alike:   [][]string{{"ではありません", "じゃありません"}},
			},
			{
				Key:     "sample-02-kore",
				Lesson:  2,
				Title:   "これ／それ／あれ",
				Pattern: "これ／それ／あれ は N です",
				Note:    "指事物的代名詞，依距離區分これ、それ、あれ。",
				Blanks:  []string{`^(これ|それ|あれ)(?:は|が)`},
				Options: []string{"これ", "それ", "あれ", "どれ", "この"},
				Alike:   [][]string{{"それ", "あれ"}},
			},
			{
				Key:     "sample-02-kono",
				Lesson:  2,
				Title:   "この／その／あの＋名詞",
				Pattern: "この／その／あの N",
				Note:    "連體詞後面必須接名詞。",
				Blanks:  []string{`^(この|その|あの)`},
				Options: []string{"この", "その", "あの", "これ", "どの"},
				Alike:   [][]string{{"その", "あの"}},
			},
			{
				Key:     "sample-03-koko",
				Lesson:  3,
				Title:   "ここ／そこ／あそこ／どこ",
				Pattern: "場所代名詞",
				Note:    "指地點的代名詞。",
				Blanks:  []string{`^(ここ|そこ|あそこ)は`, `は(どこ|あそこ)です`},
				Options: []string{"ここ", "そこ", "あそこ", "どこ", "これ"},
				Alike:   [][]string{{"そこ", "あそこ"}},
			},
		},
	}
}

// SampleCourseJSON returns an original 3-lesson course JSON matching
// SampleGrammarBook.
func SampleCourseJSON() string {
	return `{
  "book": "Sample Japanese 1",
  "lessons": [
    {
      "lesson": 1,
      "title": "第一課",
      "words": [
        {"ja": "私", "kana": "わたし", "zh": "我", "pos": "代名詞"},
        {"ja": "学生", "kana": "がくせい", "zh": "學生", "pos": "名詞"},
        {"ja": "先生", "kana": "せんせい", "zh": "老師", "pos": "名詞"}
      ],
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
      "words": [
        {"ja": "本", "kana": "ほん", "zh": "書", "pos": "名詞"},
        {"ja": "雑誌", "kana": "ざっし", "zh": "雜誌", "pos": "名詞"},
        {"ja": "辞書", "kana": "じしょ", "zh": "字典", "pos": "名詞"}
      ],
      "examples": [
        {"ja": "これは本です。", "zh": "這是書。"},
        {"ja": "それは何ですか。", "zh": "那是什麼？"},
        {"ja": "あれは何ですか。", "zh": "那是什麼？"},
        {"ja": "それは雑誌です。", "zh": "那是雜誌。"},
        {"ja": "あれは辞書です。", "zh": "那是字典。"},
        {"ja": "この本は友達がくれた日本語の辞書です。", "zh": "這本書是朋友給我的日文字典。"},
        {"ja": "この本は私のです。", "zh": "這本書是我的。"},
        {"ja": "その雑誌は山田さんのです。", "zh": "那本雜誌是山田先生的。"},
        {"ja": "あの辞書は先生のです。", "zh": "那本字典是老師的。"}
      ]
    },
    {
      "lesson": 3,
      "title": "第三課",
      "words": [
        {"ja": "学校", "kana": "がっこう", "zh": "學校", "pos": "名詞"},
        {"ja": "新聞", "kana": "しんぶん", "zh": "報紙", "pos": "名詞"},
        {"ja": "テレビ", "kana": "テレビ", "zh": "電視", "pos": "名詞"}
      ],
      "examples": [
        {"ja": "ここはデパートです。", "zh": "這裡是百貨公司。"},
        {"ja": "そこは受付です。", "zh": "那裡是服務台。"},
        {"ja": "トイレはあそこです。", "zh": "廁所在那裡。"},
        {"ja": "靴の売り場はどこですか。", "zh": "鞋子的賣場在哪裡？"},
        {"ja": "私は学校へ行きます。", "zh": "我去學校。"},
        {"ja": "私は友達に写真をもらいました。", "zh": "我從朋友那裡收到照片。"},
        {"ja": "王さんは午前8時から午後4時まで働きます。", "zh": "王先生從早上8點工作到下午4點。"},
        {"ja": "私は昨日たまごとお肉を食べませんでした。", "zh": "我昨天沒吃蛋和肉。"}
      ]
    }
  ]
}`
}

// GrammarCatalog builds a compiled GrammarCatalog from SampleGrammarBook.
func GrammarCatalog() *domain.GrammarCatalog {
	gc, err := domain.NewGrammarCatalog(SampleGrammarBook())
	if err != nil {
		panic(err)
	}
	return gc
}

// Catalog returns the full test Catalog combining Words, Particles, Cloze,
// KanaAudio, and SampleGrammarBook.
func Catalog() *domain.Catalog {
	return domain.NewCatalog(Words(), Particles(), Cloze(), KanaAudio(), GrammarCatalog())
}
