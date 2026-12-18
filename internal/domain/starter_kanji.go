package domain

import "strings"

// StarterKanji are built-in JLPT N5 kanji, written for this project, so the
// kanji drill works without an external data pack. Readings list the common
// ones first; "・" separates them in the table below.
var StarterKanji = []Kanji{
	// Numbers and money
	n5Kanji("一", "イチ・イツ", "ひと・ひと.つ", "一", "one", 1),
	n5Kanji("二", "ニ", "ふた・ふた.つ", "二", "two", 2),
	n5Kanji("三", "サン", "み・みっ.つ", "三", "three", 3),
	n5Kanji("四", "シ", "よん・よ・よっ.つ", "四", "four", 5),
	n5Kanji("五", "ゴ", "いつ・いつ.つ", "五", "five", 4),
	n5Kanji("六", "ロク", "む・むっ.つ", "六", "six", 4),
	n5Kanji("七", "シチ", "なな・なな.つ", "七", "seven", 2),
	n5Kanji("八", "ハチ", "や・やっ.つ", "八", "eight", 2),
	n5Kanji("九", "キュウ・ク", "ここの・ここの.つ", "九", "nine", 2),
	n5Kanji("十", "ジュウ", "とお", "十", "ten", 2),
	n5Kanji("百", "ヒャク", "", "百", "hundred", 6),
	n5Kanji("千", "セン", "ち", "千", "thousand", 3),
	n5Kanji("万", "マン・バン", "", "萬", "ten thousand", 3),
	n5Kanji("円", "エン", "まる.い", "圓；日圓", "circle; yen", 4),

	// Days and time
	n5Kanji("日", "ニチ・ジツ", "ひ・-か", "日；太陽", "day; sun", 4),
	n5Kanji("月", "ゲツ・ガツ", "つき", "月；月亮", "month; moon", 4),
	n5Kanji("火", "カ", "ひ", "火", "fire", 4),
	n5Kanji("水", "スイ", "みず", "水", "water", 4),
	n5Kanji("木", "モク・ボク", "き", "樹；木頭", "tree; wood", 4),
	n5Kanji("金", "キン・コン", "かね", "金；錢", "gold; money", 8),
	n5Kanji("土", "ド・ト", "つち", "土", "earth; soil", 3),
	n5Kanji("年", "ネン", "とし", "年", "year", 6),
	n5Kanji("時", "ジ", "とき", "時間；點鐘", "time; hour", 10),
	n5Kanji("分", "ブン・フン・ブ", "わ.ける", "分；分鐘", "part; minute", 4),
	n5Kanji("半", "ハン", "なか.ば", "一半", "half", 5),
	n5Kanji("今", "コン", "いま", "現在", "now", 4),
	n5Kanji("何", "カ", "なに・なん", "什麼", "what", 7),
	n5Kanji("毎", "マイ", "", "每", "every", 6),
	n5Kanji("週", "シュウ", "", "週", "week", 11),
	n5Kanji("午", "ゴ", "", "正午", "noon", 4),
	n5Kanji("前", "ゼン", "まえ", "前面；以前", "front; before", 9),
	n5Kanji("後", "ゴ・コウ", "あと・うし.ろ・のち", "後面；以後", "after; behind", 9),
	n5Kanji("先", "セン", "さき", "先；前面", "ahead; previous", 6),
	n5Kanji("間", "カン・ケン", "あいだ・ま", "之間", "interval; between", 12),

	// People
	n5Kanji("人", "ジン・ニン", "ひと", "人", "person", 2),
	n5Kanji("子", "シ・ス", "こ", "孩子", "child", 3),
	n5Kanji("女", "ジョ・ニョ", "おんな", "女", "woman", 3),
	n5Kanji("男", "ダン・ナン", "おとこ", "男", "man", 7),
	n5Kanji("父", "フ", "ちち", "父親", "father", 4),
	n5Kanji("母", "ボ", "はは", "母親", "mother", 5),
	n5Kanji("友", "ユウ", "とも", "朋友", "friend", 4),
	n5Kanji("名", "メイ・ミョウ", "な", "名字", "name", 6),
	n5Kanji("生", "セイ・ショウ", "い.きる・う.まれる・なま", "生；出生", "life; birth", 5),
	n5Kanji("学", "ガク", "まな.ぶ", "學習", "study; learning", 8),
	n5Kanji("校", "コウ", "", "學校", "school", 10),
	n5Kanji("会", "カイ", "あ.う", "見面；會", "meet; meeting", 6),
	n5Kanji("社", "シャ", "やしろ", "公司；神社", "company; shrine", 7),

	// Body
	n5Kanji("手", "シュ", "て", "手", "hand", 4),
	n5Kanji("足", "ソク", "あし・た.りる", "腳；足夠", "foot; enough", 7),
	n5Kanji("目", "モク", "め", "眼睛", "eye", 5),
	n5Kanji("耳", "ジ", "みみ", "耳朵", "ear", 6),
	n5Kanji("口", "コウ・ク", "くち", "嘴；口", "mouth", 3),

	// Nature
	n5Kanji("山", "サン", "やま", "山", "mountain", 3),
	n5Kanji("川", "セン", "かわ", "河", "river", 3),
	n5Kanji("田", "デン", "た", "田", "rice field", 5),
	n5Kanji("天", "テン", "あま", "天；天空", "heaven; sky", 4),
	n5Kanji("空", "クウ", "そら・あ.く・から", "天空；空", "sky; empty", 8),
	n5Kanji("気", "キ・ケ", "", "氣；精神", "spirit; air", 6),
	n5Kanji("雨", "ウ", "あめ", "雨", "rain", 8),
	n5Kanji("花", "カ", "はな", "花", "flower", 7),
	n5Kanji("魚", "ギョ", "さかな・うお", "魚", "fish", 11),

	// Places and directions
	n5Kanji("上", "ジョウ", "うえ・あ.がる・のぼ.る", "上", "up; above", 3),
	n5Kanji("下", "カ・ゲ", "した・さ.がる・くだ.さる", "下", "down; below", 3),
	n5Kanji("中", "チュウ", "なか", "中；裡面", "middle; inside", 4),
	n5Kanji("外", "ガイ・ゲ", "そと・ほか", "外面", "outside", 5),
	n5Kanji("右", "ウ・ユウ", "みぎ", "右", "right", 5),
	n5Kanji("左", "サ", "ひだり", "左", "left", 5),
	n5Kanji("東", "トウ", "ひがし", "東", "east", 8),
	n5Kanji("西", "セイ・サイ", "にし", "西", "west", 6),
	n5Kanji("南", "ナン", "みなみ", "南", "south", 9),
	n5Kanji("北", "ホク", "きた", "北", "north", 5),
	n5Kanji("国", "コク", "くに", "國家", "country", 8),
	n5Kanji("道", "ドウ", "みち", "道路", "road; way", 12),
	n5Kanji("駅", "エキ", "", "車站", "station", 14),
	n5Kanji("店", "テン", "みせ", "店", "shop", 8),
	n5Kanji("電", "デン", "", "電", "electricity", 13),
	n5Kanji("車", "シャ", "くるま", "車", "car; vehicle", 7),
	n5Kanji("本", "ホン", "もと", "書；根本", "book; origin", 5),
	n5Kanji("語", "ゴ", "かた.る", "語言", "language; word", 14),

	// Describing words
	n5Kanji("大", "ダイ・タイ", "おお.きい", "大", "big", 3),
	n5Kanji("小", "ショウ", "ちい.さい・こ", "小", "small", 3),
	n5Kanji("高", "コウ", "たか.い", "高；貴", "tall; expensive", 10),
	n5Kanji("安", "アン", "やす.い", "便宜；安心", "cheap; peaceful", 6),
	n5Kanji("長", "チョウ", "なが.い", "長", "long", 8),
	n5Kanji("新", "シン", "あたら.しい", "新", "new", 13),
	n5Kanji("古", "コ", "ふる.い", "舊", "old", 5),
	n5Kanji("白", "ハク", "しろ・しろ.い", "白", "white", 5),
	n5Kanji("多", "タ", "おお.い", "多", "many", 6),
	n5Kanji("少", "ショウ", "すく.ない・すこ.し", "少", "few; a little", 4),

	// Actions
	n5Kanji("見", "ケン", "み.る", "看", "see", 7),
	n5Kanji("行", "コウ・ギョウ", "い.く・おこな.う", "去；進行", "go; carry out", 6),
	n5Kanji("来", "ライ", "く.る", "來", "come", 7),
	n5Kanji("出", "シュツ", "で.る・だ.す", "出去；拿出", "go out; take out", 5),
	n5Kanji("入", "ニュウ", "はい.る・い.れる", "進入；放入", "enter; put in", 2),
	n5Kanji("休", "キュウ", "やす.む", "休息", "rest", 6),
	n5Kanji("食", "ショク", "た.べる", "吃", "eat", 9),
	n5Kanji("飲", "イン", "の.む", "喝", "drink", 12),
	n5Kanji("言", "ゲン・ゴン", "い.う", "說", "say", 7),
	n5Kanji("話", "ワ", "はな.す・はなし", "說話；故事", "talk; story", 13),
	n5Kanji("読", "ドク", "よ.む", "讀", "read", 14),
	n5Kanji("書", "ショ", "か.く", "寫", "write", 10),
	n5Kanji("聞", "ブン", "き.く", "聽；問", "hear; ask", 14),
	n5Kanji("買", "バイ", "か.う", "買", "buy", 12),
	n5Kanji("立", "リツ", "た.つ", "站", "stand", 5),
}

func n5Kanji(char, on, kun, meaning, meaningEN string, strokes int) Kanji {
	return Kanji{
		Char:      char,
		On:        splitKanjiReadings(on),
		Kun:       splitKanjiReadings(kun),
		Meaning:   meaning,
		MeaningEN: meaningEN,
		Strokes:   strokes,
		Level:     LevelN5,
		Pinyin:    starterPinyin[char],
	}
}

// starterPinyin is each starter kanji's Mandarin reading as taught in Taiwan,
// keyed by its Japanese form (学 for 學).
var starterPinyin = map[string]string{
	"一": "yī", "二": "èr", "三": "sān", "四": "sì", "五": "wǔ", "六": "liù", "七": "qī", "八": "bā", "九": "jiǔ", "十": "shí",
	"百": "bǎi", "千": "qiān", "万": "wàn", "円": "yuán", "日": "rì", "月": "yuè", "火": "huǒ", "水": "shuǐ", "木": "mù", "金": "jīn",
	"土": "tǔ", "年": "nián", "時": "shí", "分": "fēn", "半": "bàn", "今": "jīn", "何": "hé", "毎": "měi", "週": "zhōu", "午": "wǔ",
	"前": "qián", "後": "hòu", "先": "xiān", "間": "jiān", "人": "rén", "子": "zǐ", "女": "nǚ", "男": "nán", "父": "fù", "母": "mǔ",
	"友": "yǒu", "名": "míng", "生": "shēng", "学": "xué", "校": "xiào", "会": "huì", "社": "shè", "手": "shǒu", "足": "zú", "目": "mù",
	"耳": "ěr", "口": "kǒu", "山": "shān", "川": "chuān", "田": "tián", "天": "tiān", "空": "kōng", "気": "qì", "雨": "yǔ", "花": "huā",
	"魚": "yú", "上": "shàng", "下": "xià", "中": "zhōng", "外": "wài", "右": "yòu", "左": "zuǒ", "東": "dōng", "西": "xī", "南": "nán",
	"北": "běi", "国": "guó", "道": "dào", "駅": "yì", "店": "diàn", "電": "diàn", "車": "chē", "本": "běn", "語": "yǔ", "大": "dà",
	"小": "xiǎo", "高": "gāo", "安": "ān", "長": "cháng", "新": "xīn", "古": "gǔ", "白": "bái", "多": "duō", "少": "shǎo", "見": "jiàn",
	"行": "xíng", "来": "lái", "出": "chū", "入": "rù", "休": "xiū", "食": "shí", "飲": "yǐn", "言": "yán", "話": "huà", "読": "dú",
	"書": "shū", "聞": "wén", "買": "mǎi", "立": "lì",
}

func splitKanjiReadings(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "・")
}
