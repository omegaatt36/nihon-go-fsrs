package domain

// passageWords are the words of the built-in N5 passages that StarterWords
// leaves to a data pack. Without them an app with no pack could never call a
// passage readable. The glosses were written for this project.
var passageWords = []Word{
	extra("初め", "はじめ", "[名]開始，一開始", "beginning", LevelN5),
	extra("私", "わたし", "[代]我", "I, me", LevelN5),
	extra("会社", "かいしゃ", "[名]公司", "company", LevelN5),
	extra("大学", "だいがく", "[名]大學", "university", LevelN5),
	extra("学生", "がくせい", "[名]學生", "student", LevelN5),
	extra("日本人", "にほんじん", "[名]日本人", "Japanese person", LevelN5),
	extra("いいえ", "いいえ", "[感]不，不是", "no", LevelN5),
	extra("先生", "せんせい", "[名]老師", "teacher", LevelN5),
	extra("どうぞ", "どうぞ", "[副]請", "please, go ahead", LevelN5),
	extra("よろしく", "よろしく", "[副]請多指教", "nice to meet you; please treat me well", LevelN5),
	extra("本", "ほん", "[名]書", "book", LevelN5),
	extra("日本語", "にほんご", "[名]日語，日文", "Japanese (language)", LevelN5),
	extra("何", "なに", "[代]什麼", "what", LevelN5),
	extra("雑誌", "ざっし", "[名]雜誌", "magazine", LevelN5),
	extra("英語", "えいご", "[名]英語，英文", "English (language)", LevelN5),
	extra("鞄", "かばん", "[名]包包，書包", "bag", LevelN5),
	extra("誰", "だれ", "[代]誰", "who", LevelN5),
	extra("カメラ", "カメラ", "[名]相機", "camera", LevelN5),
	extra("違う", "ちがう", "[自動1]不同；不對", "to differ; to be wrong", LevelN5),
	extra("これ", "これ", "[代]這個", "this", LevelN5),
	extra("それ", "それ", "[代]那個（靠近對方）", "that (near you)", LevelN5),
	extra("ここ", "ここ", "[代]這裡", "here", LevelN5),
	extra("そこ", "そこ", "[代]那裡（靠近對方）", "there (near you)", LevelN5),
	extra("あそこ", "あそこ", "[代]那裡（離雙方都遠）", "over there", LevelN5),
	extra("どこ", "どこ", "[代]哪裡", "where", LevelN5),
	extra("この", "この", "[連體]這個～", "this (+ noun)", LevelN5),
	extra("その", "その", "[連體]那個～（靠近對方）", "that (+ noun, near you)", LevelN5),
	extra("あの", "あの", "[連體]那個～（離雙方都遠）", "that (+ noun, over there)", LevelN5),
	extra("どちら", "どちら", "[代]哪一個；哪一邊", "which one; which way", LevelN5),
	extra("デパート", "デパート", "[名]百貨公司", "department store", LevelN5),
	extra("靴", "くつ", "[名]鞋子", "shoes", LevelN5),
	extra("売り場", "うりば", "[名]賣場，專櫃", "sales counter, department", LevelN4),
	extra("受付", "うけつけ", "[名]服務台，櫃台", "reception desk", LevelN4),
	extra("トイレ", "トイレ", "[名]廁所", "toilet, restroom", LevelN5),
	extra("いくら", "いくら", "[代]多少錢", "how much", LevelN5),
	extra("時計", "とけい", "[名]時鐘，手錶", "clock, watch", LevelN5),
	extra("そう", "そう", "[副]那樣；是的", "so, that way; yes", LevelN5),
	extra("毎朝", "まいあさ", "[名]每天早上", "every morning", LevelN5),
	extra("起きる", "おきる", "[自動2]起床；醒來", "to get up; to wake up", LevelN5),
	extra("火曜日", "かようび", "[名]星期二", "Tuesday", LevelN5),
	extra("土曜日", "どようび", "[名]星期六", "Saturday", LevelN5),
	extra("日曜日", "にちようび", "[名]星期日", "Sunday", LevelN5),
	extra("休む", "やすむ", "[自動1]休息；請假", "to rest; to take time off", LevelN5),
	extra("勉強", "べんきょう", "[名•他動3]讀書，學習", "study", LevelN5),
	extra("昨日", "きのう", "[名]昨天", "yesterday", LevelN5),
	extra("寝る", "ねる", "[自動2]睡覺", "to go to bed, to sleep", LevelN5),
	extra("今朝", "けさ", "[名]今天早上", "this morning", LevelN5),
	extra("毎日", "まいにち", "[名]每天", "every day", LevelN5),
	extra("自転車", "じてんしゃ", "[名]腳踏車", "bicycle", LevelN5),
	extra("学校", "がっこう", "[名]學校", "school", LevelN5),
	extra("行く", "いく", "[自動1]去", "to go", LevelN5),
	extra("友達", "ともだち", "[名]朋友", "friend", LevelN5),
	extra("電車", "でんしゃ", "[名]電車", "train", LevelN5),
	extra("来る", "くる", "[自動3]來", "to come", LevelN5),
	extra("先週", "せんしゅう", "[名]上週", "last week", LevelN5),
	extra("家族", "かぞく", "[名]家人，家族", "family", LevelN5),
	extra("家", "いえ", "[名]家，房子", "house, home", LevelN5),
	extra("帰る", "かえる", "[自動1]回去，回家", "to go home, to return", LevelN5),
	extra("来月", "らいげつ", "[名]下個月", "next month", LevelN5),
	extra("新幹線", "しんかんせん", "[名]新幹線", "bullet train", LevelN4),
	extra("映画", "えいが", "[名]電影", "movie", LevelN5),
	extra("見る", "みる", "[他動2]看", "to see, to watch", LevelN5),
	extra("図書館", "としょかん", "[名]圖書館", "library", LevelN5),
	extra("読む", "よむ", "[他動1]讀，看（書）", "to read", LevelN5),
	extra("夜", "よる", "[名]晚上", "night", LevelN5),
	extra("駅", "えき", "[名]車站", "station", LevelN5),
	extra("会う", "あう", "[自動1]見面，遇見", "to meet", LevelN5),
	extra("一緒", "いっしょ", "[名]一起", "together", LevelN5),
	extra("晩", "ばん", "[名]晚上", "evening", LevelN5),
	extra("ご飯", "ごはん", "[名]飯；餐", "cooked rice; meal", LevelN5),
	extra("明日", "あした", "[名]明天", "tomorrow", LevelN5),
	extra("いい", "いい", "[イ形]好", "good", LevelN5),
	extra("公園", "こうえん", "[名]公園", "park", LevelN5),
	extra("写真", "しゃしん", "[名]照片", "photo", LevelN5),
	extra("撮る", "とる", "[他動1]拍（照）", "to take (a photo)", LevelN5),
	extra("習う", "ならう", "[他動1]（跟人）學習", "to learn (from someone)", LevelN5),
	extra("中国語", "ちゅうごくご", "[名]中文", "Chinese (language)", LevelN5),
	extra("教える", "おしえる", "[他動2]教；告訴", "to teach; to tell", LevelN5),
	extra("今日", "きょう", "[名]今天", "today", LevelN5),
	extra("誕生日", "たんじょうび", "[名]生日", "birthday", LevelN5),
	extra("カード", "カード", "[名]卡片", "card", LevelN5),
	extra("書く", "かく", "[他動1]寫", "to write", LevelN5),
	extra("あげる", "あげる", "[他動2]給（別人）", "to give (to someone)", LevelN5),
	extra("チョコレート", "チョコレート", "[名]巧克力", "chocolate", LevelN5),
	extra("もらう", "もらう", "[他動1]得到，收到", "to receive", LevelN5),
	extra("もう", "もう", "[副]已經", "already", LevelN5),
	extra("宿題", "しゅくだい", "[名]作業，功課", "homework", LevelN5),
	extra("まだ", "まだ", "[副]還，尚未", "still, not yet", LevelN5),
	extra("これから", "これから", "[副]接下來，從現在起", "from now on", LevelN5),
	extra("する", "する", "[他動3]做", "to do", LevelN5),
	extra("生活", "せいかつ", "[名•自動3]生活", "life, living", LevelN4),
	extra("どう", "どう", "[副]如何，怎麼樣", "how", LevelN5),
	extra("とても", "とても", "[副]非常", "very", LevelN5),
	extra("楽しい", "たのしい", "[イ形]快樂的，愉快的", "fun, enjoyable", LevelN5),
	extra("町", "まち", "[名]城鎮，街道", "town", LevelN5),
	extra("小さい", "ちいさい", "[イ形]小的", "small", LevelN5),
	extra("静か", "しずか", "[ナ形]安靜的", "quiet", LevelN5),
	extra("そして", "そして", "[接續]然後，而且", "and, and then", LevelN5),
	extra("レストラン", "レストラン", "[名]餐廳", "restaurant", LevelN5),
	extra("料理", "りょうり", "[名•他動3]料理，菜；做菜", "cooking, dish", LevelN5),
	extra("おいしい", "おいしい", "[イ形]好吃的", "delicious", LevelN5),
	extra("高い", "たかい", "[イ形]高的；貴的", "high, tall; expensive", LevelN5),
	extra("難しい", "むずかしい", "[イ形]困難的", "difficult", LevelN5),
	extra("面白い", "おもしろい", "[イ形]有趣的", "interesting, funny", LevelN5),
	extra("親切", "しんせつ", "[ナ形]親切的", "kind", LevelN4),
	extra("仕事", "しごと", "[名]工作", "work, job", LevelN5),
	extra("忙しい", "いそがしい", "[イ形]忙碌的", "busy", LevelN5),
	extra("有名", "ゆうめい", "[ナ形]有名的", "famous", LevelN5),
	extra("山", "やま", "[名]山", "mountain", LevelN5),
	extra("あまり", "あまり", "[副]（不）太，（不）怎麼", "(not) very", LevelN5),
	extra("寒い", "さむい", "[イ形]寒冷的", "cold (weather)", LevelN5),
	extra("好き", "すき", "[ナ形]喜歡的", "liked, favourite", LevelN5),
	extra("妻", "つま", "[名]妻子，太太", "(my) wife", LevelN4),
	extra("上手", "じょうず", "[ナ形]擅長的", "good at", LevelN5),
	extra("下手", "へた", "[ナ形]不擅長的", "bad at", LevelN5),
	extra("片仮名", "かたかな", "[名]片假名", "katakana", LevelN5),
	extra("よく", "よく", "[副]很好地；經常", "well; often", LevelN5),
	extra("分かる", "わかる", "[自動1]懂，明白", "to understand", LevelN5),
	extra("漢字", "かんじ", "[名]漢字", "kanji", LevelN5),
	extra("少し", "すこし", "[副]一點，稍微", "a little", LevelN5),
	extra("どうして", "どうして", "[副]為什麼", "why", LevelN5),
	extra("部屋", "へや", "[名]房間", "room", LevelN5),
	extra("机", "つくえ", "[名]書桌", "desk", LevelN5),
	extra("椅子", "いす", "[名]椅子", "chair", LevelN5),
	extra("本棚", "ほんだな", "[名]書架", "bookshelf", LevelN5),
	extra("窓", "まど", "[名]窗戶", "window", LevelN5),
	extra("近く", "ちかく", "[名]附近", "nearby", LevelN5),
	extra("猫", "ねこ", "[名]貓", "cat", LevelN5),
	extra("ドア", "ドア", "[名]門", "door", LevelN5),
	extra("前", "まえ", "[名]前面；之前", "front; before", LevelN5),
	extra("犬", "いぬ", "[名]狗", "dog", LevelN5),
	extra("隣", "となり", "[名]隔壁，旁邊", "next to, next door", LevelN5),
	extra("コンビニ", "コンビニ", "[名]便利商店", "convenience store", LevelN5),
	extra("後ろ", "うしろ", "[名]後面", "behind", LevelN5),
	extra("池", "いけ", "[名]池塘", "pond", LevelN5),
	extra("魚", "さかな", "[名]魚", "fish", LevelN5),
	extra("ある", "ある", "[自動1]有，在（沒有生命的東西）", "to exist, to have (things)", LevelN5),
	extra("いる", "いる", "[自動2]有，在（人或動物）", "to exist, to have (people, animals)", LevelN5),
	extra("父", "ちち", "[名]（自己的）父親", "(my) father", LevelN5),
	extra("兄", "あに", "[名]（自己的）哥哥", "(my) older brother", LevelN5),
	extra("妹", "いもうと", "[名]（自己的）妹妹", "(my) younger sister", LevelN5),
	extra("車", "くるま", "[名]車子", "car", LevelN5),
	extra("かかる", "かかる", "[自動1]花費（時間、金錢）", "to take (time), to cost", LevelN5),
	extra("コーヒー", "コーヒー", "[名]咖啡", "coffee", LevelN5),
	extra("買う", "かう", "[他動1]買", "to buy", LevelN5),
	extra("りんご", "りんご", "[名]蘋果", "apple", LevelN5),
	extra("五つ", "いつつ", "[名]五個", "five (things)", LevelN5),
	extra("先月", "せんげつ", "[名]上個月", "last month", LevelN5),
	extra("多い", "おおい", "[イ形]多的", "many, much", LevelN5),
	extra("秋", "あき", "[名]秋天", "autumn", LevelN5),
	extra("一番", "いちばん", "[副]最；第一", "most; number one", LevelN5),
	extra("夏", "なつ", "[名]夏天", "summer", LevelN5),
	extra("涼しい", "すずしい", "[イ形]涼爽的", "cool (weather)", LevelN5),
	extra("すき焼き", "すきやき", "[名]壽喜燒", "sukiyaki", LevelN5),
	extra("ラーメン", "ラーメン", "[名]拉麵", "ramen", LevelN5),
}

// BuiltinWords returns the word list of an app without a data pack.
func BuiltinWords() []Word {
	return MergeVocabulary(StarterWords, passageWords)
}

// WithBuiltinWords returns a data pack's words followed by the built-in ones it
// lacks. A passage word is also left out when the pack has it under another
// spelling, such as 有る for ある or かばん for 鞄, so nobody learns it twice.
func WithBuiltinWords(pack []Word) []Word {
	out := MergeVocabulary(pack, StarterWords)
	spelled := make(map[string]bool, len(out))
	type sound struct {
		kana  string
		level JLPTLevel
	}
	heard, inKana := map[sound]bool{}, map[sound]bool{}
	for _, w := range out {
		for _, spelling := range append([]string{w.Kanji}, w.Alts...) {
			spelled[spelling] = true
		}
		s := sound{w.Kana, w.Level}
		heard[s] = true
		inKana[s] = inKana[s] || w.KanaOnly()
	}
	for _, w := range passageWords {
		s := sound{w.Kana, w.Level}
		if spelled[w.Kanji] || inKana[s] || w.KanaOnly() && heard[s] {
			continue
		}
		out = append(out, w)
	}
	return out
}
