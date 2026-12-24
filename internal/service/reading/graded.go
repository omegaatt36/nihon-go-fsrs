package reading

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// gradedLine is one sentence of a graded passage: Japanese with
// word[reading] furigana (see domain.ParseRuby), its Chinese translation,
// and its English translation.
type gradedLine struct {
	JA string
	ZH string
	EN string
}

type gradedText struct {
	Lesson  int
	Topic   string
	TopicEN string
	Title   string
	// Names — see Article.Names.
	Names []string
	Lines []gradedLine
}

// gradedTexts are original N5 graded passages written for this app, ordered
// from introductory sentences to elementary grammar and counters. Each line
// pairs furigana-annotated Japanese with Traditional Chinese and English translations.
var gradedTexts = []gradedText{
	{Lesson: 1, Topic: "初次見面", TopicEN: "Nice to meet you", Title: "初めまして", Names: []string{"王", "ウメ"}, Lines: []gradedLine{
		{"初[はじ]めまして。", "初次見面。", "Nice to meet you."},
		{"私[わたし]は 王[おう]です。", "我姓王。", "I am Wang."},
		{"台湾[たいわん] 人[じん]です。", "我是台灣人。", "I am Taiwanese."},
		{"会社員[かいしゃいん]ではありません。", "我不是公司職員。", "I am not an office worker."},
		{"ウメ 大学[だいがく]の 学生[がくせい]です。", "我是梅大學的學生。", "I am a student at Ume University."},
		{"あの 人[ひと]は 山田[やまだ]さんです。", "那個人是山田先生。", "That person is Mr. Yamada."},
		{"山田[やまだ]さんは 日本[にほん] 人[じん]です。", "山田先生是日本人。", "Mr. Yamada is Japanese."},
		{"山田[やまだ]さんも 学生[がくせい]ですか。", "山田先生也是學生嗎？", "Is Mr. Yamada a student too?"},
		{"いいえ、 学生[がくせい]じゃありません。", "不，不是學生。", "No, he is not a student."},
		{"ウメ 大学[だいがく]の 先生[せんせい]です。", "是梅大學的老師。", "He is a teacher at Ume University."},
		{"どうぞよろしくお 願[ねが]いします。", "請多多指教。", "Pleased to meet you."},
	}},
	{Lesson: 2, Topic: "在圖書館", TopicEN: "At the library", Title: "これは何ですか", Lines: []gradedLine{
		{"これは 本[ほん]です。", "這是書。", "This is a book."},
		{"日本語[にほんご]の 本[ほん]です。", "是日文的書。", "It is a Japanese book."},
		{"それは 何[なん]ですか。", "那是什麼？", "What is that?"},
		{"それは 雑誌[ざっし]です。", "那是雜誌。", "That is a magazine."},
		{"英語[えいご]の 雑誌[ざっし]ですか、 日本語[にほんご]の 雑誌[ざっし]ですか。", "是英文雜誌，還是日文雜誌？", "Is it an English magazine or a Japanese magazine?"},
		{"英語[えいご]の 雑誌[ざっし]です。", "是英文雜誌。", "It is an English magazine."},
		{"あの 鞄[かばん]は 誰[だれ]のですか。", "那個包包是誰的？", "Whose bag is that over there?"},
		{"山田[やまだ]さんのです。", "是山田先生的。", "It is Mr. Yamada's."},
		{"このカメラも 山田[やまだ]さんのですか。", "這台相機也是山田先生的嗎？", "Is this camera Mr. Yamada's too?"},
		{"いいえ、 違[ちが]います。", "不，不是。", "No, it isn't."},
		{"私[わたし]のです。", "是我的。", "It is mine."},
	}},
	{Lesson: 3, Topic: "百貨公司", TopicEN: "Department store", Title: "デパート", Lines: []gradedLine{
		{"ここはデパートです。", "這裡是百貨公司。", "This is a department store."},
		{"靴[くつ]の 売り場[うりば]はどこですか。", "鞋子的賣場在哪裡？", "Where is the shoe department?"},
		{"靴[くつ]の 売り場[うりば]は 三階[さんがい]です。", "鞋子的賣場在三樓。", "The shoe department is on the third floor."},
		{"あそこは 受付[うけつけ]です。", "那裡是服務台。", "Over there is the reception desk."},
		{"トイレはどこですか。", "廁所在哪裡？", "Where is the restroom?"},
		{"トイレはそこです。", "廁所在那邊。", "The restroom is right there."},
		{"この 靴[くつ]はいくらですか。", "這雙鞋多少錢？", "How much are these shoes?"},
		{"三千[さんぜん] 円[えん]です。", "三千日圓。", "They are 3,000 yen."},
		{"その 時計[とけい]はどこのですか。", "那支手錶是哪裡的？", "Where is that watch made?"},
		{"日本[にほん]のです。", "是日本的。", "It is from Japan."},
		{"そうですか。", "這樣啊。", "Is that so?"},
	}},
	{Lesson: 4, Topic: "工作", TopicEN: "Daily schedule", Title: "私の毎日", Lines: []gradedLine{
		{"私[わたし]は 毎朝[まいあさ] 六時[ろくじ]に 起[お]きます。", "我每天早上六點起床。", "I wake up at 6 a.m. every morning."},
		{"会社[かいしゃ]は 九時[くじ]から 五時[ごじ]までです。", "公司是九點到五點。", "Work is from 9 to 5."},
		{"火曜日[かようび]から 土曜日[どようび]まで 働[はたら]きます。", "我從星期二工作到星期六。", "I work from Tuesday to Saturday."},
		{"日曜日[にちようび]は 休[やす]みます。", "星期日休息。", "I rest on Sunday."},
		{"毎晩[まいばん] 勉強[べんきょう]します。", "我每天晚上讀書。", "I study every evening."},
		{"昨日[きのう]は 勉強[べんきょう]しませんでした。", "昨天沒有讀書。", "I didn't study yesterday."},
		{"昨日[きのう]は 十一時[じゅういちじ]に 寝[ね]ました。", "昨天十一點睡覺。", "Yesterday I went to bed at 11 p.m."},
		{"今朝[けさ]は 七時[しちじ]に 起[お]きました。", "今天早上七點起床。", "This morning I woke up at 7 a.m."},
		{"今晩[こんばん]は 勉強[べんきょう]します。", "今天晚上要讀書。", "I will study tonight."},
	}},
	{Lesson: 5, Topic: "騎腳踏車去", TopicEN: "Going by bicycle", Title: "自転車で学校へ", Lines: []gradedLine{
		{"私[わたし]は 毎日[まいにち] 自転車[じてんしゃ]で 学校[がっこう]へ 行[い]きます。", "我每天騎腳踏車去學校。", "I go to school by bicycle every day."},
		{"友達[ともだち]は 電車[でんしゃ]で 来[き]ます。", "朋友搭電車來。", "My friend comes by train."},
		{"先週[せんしゅう]の 日曜日[にちようび]、 家族[かぞく]と 夜市[よいち]へ 行[い]きました。", "上週日和家人去了夜市。", "Last Sunday, I went to the night market with my family."},
		{"バスで 行[い]きました。", "是搭公車去的。", "We went by bus."},
		{"十時[じゅうじ]に 家[いえ]へ 帰[かえ]りました。", "十點回到家。", "I returned home at 10 p.m."},
		{"来月[らいげつ]、 友達[ともだち]と 日本[にほん]へ 行[い]きます。", "下個月要和朋友去日本。", "Next month, I am going to Japan with a friend."},
		{"飛行機[ひこうき]で 行[い]きます。", "搭飛機去。", "We will go by airplane."},
		{"東京[とうきょう]から 京都[きょうと]まで 新幹線[しんかんせん]で 行[い]きます。", "從東京到京都搭新幹線。", "We will take the Shinkansen from Tokyo to Kyoto."},
		{"台湾[たいわん]へはいつ 帰[かえ]りますか。", "什麼時候回台灣呢？", "When will you return to Taiwan?"},
		{"来月[らいげつ]の 三十日[さんじゅうにち]に 帰[かえ]ります。", "下個月三十號回來。", "I will return on the 30th of next month."},
	}},
	{Lesson: 6, Topic: "一起看電影吧", TopicEN: "Shall we watch a movie?", Title: "一緒に映画を見ませんか", Lines: []gradedLine{
		{"昨日[きのう]、 家[いえ]で 映画[えいが]を 見[み]ました。", "昨天在家看了電影。", "Yesterday I watched a movie at home."},
		{"山田[やまだ]さんは 図書館[としょかん]で 本[ほん]を 読[よ]みました。", "山田先生在圖書館看了書。", "Mr. Yamada read a book at the library."},
		{"夜[よる]、 駅[えき]で 山田[やまだ]さんに 会[あ]いました。", "晚上在車站和山田先生見了面。", "In the evening, I met Mr. Yamada at the station."},
		{"一緒[いっしょ]に 晩ご飯[ばんごはん]を 食[た]べました。", "一起吃了晚餐。", "We ate dinner together."},
		{"私[わたし]はビールを 飲[の]みました。", "我喝了啤酒。", "I drank beer."},
		{"山田[やまだ]さんは 何[なに]も 飲[の]みませんでした。", "山田先生什麼都沒喝。", "Mr. Yamada didn't drink anything."},
		{"「 明日[あした]、 一緒[いっしょ]に 映画[えいが]を 見[み]ませんか。」", "「明天要不要一起看電影？」", "\"Won't you watch a movie together tomorrow?\""},
		{"「いいですね。」", "「好啊。」", "\"Sounds good.\""},
		{"「 公園[こうえん]で 写真[しゃしん]も 撮[と]りましょう。」", "「也在公園拍照吧。」", "\"Let's take photos at the park too.\""},
	}},
	{Lesson: 7, Topic: "教我吧", TopicEN: "Teach me", Title: "日本語を習います", Lines: []gradedLine{
		{"私[わたし]は 山田[やまだ]さんに 日本語[にほんご]を 習[なら]います。", "我跟山田先生學日文。", "I learn Japanese from Mr. Yamada."},
		{"私[わたし]は 山田[やまだ]さんに 中国語[ちゅうごくご]を 教[おし]えます。", "我教山田先生中文。", "I teach Chinese to Mr. Yamada."},
		{"今日[きょう]は 山田[やまだ]さんの 誕生日[たんじょうび]です。", "今天是山田先生的生日。", "Today is Mr. Yamada's birthday."},
		{"私[わたし]は 日本語[にほんご]でカードを 書[か]きました。", "我用日文寫了卡片。", "I wrote a card in Japanese."},
		{"山田[やまだ]さんにカードと 花[はな]をあげました。", "我送了卡片和花給山田先生。", "I gave a card and flowers to Mr. Yamada."},
		{"山田[やまだ]さんにチョコレートをもらいました。", "我從山田先生那裡收到了巧克力。", "I received chocolate from Mr. Yamada."},
		{"「もう 宿題[しゅくだい]をしましたか。」", "「已經寫功課了嗎？」", "\"Have you done your homework yet?\""},
		{"「いいえ、まだです。」", "「不，還沒。」", "\"No, not yet.\""},
		{"これからします。", "現在開始寫。", "I will do it from now."},
	}},
	{Lesson: 8, Topic: "日本的生活", TopicEN: "Life in Japan", Title: "日本の生活", Lines: []gradedLine{
		{"日本[にほん]の 生活[せいかつ]はどうですか。", "日本的生活怎麼樣？", "How is life in Japan?"},
		{"とても 楽[たの]しいです。", "非常開心。", "It is very enjoyable."},
		{"私[わたし]の 町[まち]は 小[ちい]さいです。", "我住的城鎮很小。", "My town is small."},
		{"そして、 静[しず]かです。", "而且很安靜。", "And it is quiet."},
		{"レストランの 料理[りょうり]はおいしいですが、 高[たか]いです。", "餐廳的料理很好吃，但是很貴。", "Restaurant food is delicious, though expensive."},
		{"日本語[にほんご]は 難[むずか]しいですが、 面白[おもしろ]いです。", "日文很難，但是很有趣。", "Japanese is difficult, yet interesting."},
		{"先生[せんせい]は 親切[しんせつ]な 人[ひと]です。", "老師是很親切的人。", "My teacher is a kind person."},
		{"仕事[しごと]は 忙[いそが]しいです。", "工作很忙。", "Work is busy."},
		{"富士山[ふじさん]は 有名[ゆうめい]な 山[やま]です。", "富士山是有名的山。", "Mount Fuji is a famous mountain."},
		{"今日[きょう]はあまり 寒[さむ]くないです。", "今天不太冷。", "It is not very cold today."},
	}},
	{Lesson: 9, Topic: "喜歡什麼料理呢？", TopicEN: "Favorite cuisine", Title: "好きな料理", Lines: []gradedLine{
		{"私[わたし]は 日本料理[にほんりょうり]が 好[す]きです。", "我喜歡日本料理。", "I like Japanese food."},
		{"妻[つま]は 中華料理[ちゅうかりょうり]が 好[す]きです。", "我太太喜歡中華料理。", "My wife likes Chinese food."},
		{"妻[つま]は 料理[りょうり]がとても 上手[じょうず]です。", "我太太很會做菜。", "My wife is very good at cooking."},
		{"私[わたし]は 料理[りょうり]が 下手[へた]です。", "我不太會做菜。", "I am bad at cooking."},
		{"私[わたし]は 毎日[まいにち] 日本語[にほんご]を 勉強[べんきょう]します。", "我每天學日文。", "I study Japanese every day."},
		{"平仮名[ひらがな]と 片仮名[かたかな]がよく 分[わ]かります。", "平假名和片假名我都很懂。", "I understand hiragana and katakana well."},
		{"漢字[かんじ]は 少[すこ]し 分[わ]かります。", "漢字懂一點。", "I understand kanji a little."},
		{"どうして 日本語[にほんご]を 勉強[べんきょう]しますか。", "為什麼學日文呢？", "Why do you study Japanese?"},
		{"日本[にほん]の 映画[えいが]が 好[す]きですから。", "因為我喜歡日本電影。", "Because I like Japanese movies."},
	}},
	{Lesson: 10, Topic: "這裡", TopicEN: "My room & neighborhood", Title: "私の部屋", Lines: []gradedLine{
		{"私[わたし]の 部屋[へや]に 机[つくえ]と 椅子[いす]があります。", "我的房間裡有書桌和椅子。", "There is a desk and a chair in my room."},
		{"机[つくえ]の 上[うえ]にパソコンがあります。", "書桌上有電腦。", "There is a computer on the desk."},
		{"本棚[ほんだな]に 本[ほん]や 雑誌[ざっし]などがあります。", "書架上有書和雜誌等等。", "There are books, magazines, and the like on the bookshelf."},
		{"窓[まど]の 近[ちか]くに 猫[ねこ]がいます。", "窗戶附近有貓。", "There is a cat near the window."},
		{"ドアの 前[まえ]に 犬[いぬ]がいます。", "門前面有狗。", "There is a dog in front of the door."},
		{"家[いえ]の 隣[となり]にコンビニがあります。", "家隔壁有便利商店。", "There is a convenience store next to my house."},
		{"コンビニの 後[うし]ろに 公園[こうえん]があります。", "便利商店後面有公園。", "There is a park behind the convenience store."},
		{"公園[こうえん]に 池[いけ]があります。", "公園裡有池塘。", "There is a pond in the park."},
		{"池[いけ]の 中[なか]に 魚[さかな]がいます。", "池塘裡有魚。", "There are fish in the pond."},
	}},
	{Lesson: 11, Topic: "家人與數量", TopicEN: "Family & counters", Title: "私の家族", Lines: []gradedLine{
		{"私[わたし]の 家族[かぞく]は 五人[ごにん]です。", "我家有五個人。", "There are five people in my family."},
		{"父[ちち]と 母[はは]と 兄[あに]と 妹[いもうと]がいます。", "有爸爸、媽媽、哥哥和妹妹。", "I have a father, mother, older brother, and younger sister."},
		{"家[いえ]に 犬[いぬ]が 二匹[にひき]います。", "家裡有兩隻狗。", "We have two dogs at home."},
		{"車[くるま]が 一台[いちだい]あります。", "有一台車。", "We have one car."},
		{"家[いえ]から 会社[かいしゃ]まで 電車[でんしゃ]で 一時間[いちじかん]くらいかかります。", "從家裡到公司搭電車大約要一個小時。", "It takes about one hour by train from home to work."},
		{"一週間[いっしゅうかん]に 二回[にかい] 日本語[にほんご]を 習[なら]います。", "一週學兩次日文。", "I study Japanese twice a week."},
		{"毎朝[まいあさ]コーヒーを 二杯[にはい] 飲[の]みます。", "每天早上喝兩杯咖啡。", "I drink two cups of coffee every morning."},
		{"昨日[きのう]、 本[ほん]を 三冊[さんさつ] 買[か]いました。", "昨天買了三本書。", "Yesterday I bought three books."},
		{"りんごも 五[いつ]つ 買[か]いました。", "也買了五顆蘋果。", "I bought five apples as well."},
	}},
	{Lesson: 12, Topic: "奈良和京都", TopicEN: "Kyoto and Nara", Title: "京都と奈良", Lines: []gradedLine{
		{"先月[せんげつ]、 京都[きょうと]と 奈良[なら]へ 行[い]きました。", "上個月去了京都和奈良。", "Last month, I went to Kyoto and Nara."},
		{"京都[きょうと]は 奈良[なら]より 人[ひと]が 多[おお]いです。", "京都的人比奈良多。", "Kyoto has more people than Nara."},
		{"奈良[なら]は 京都[きょうと]より 静[しず]かです。", "奈良比京都安靜。", "Nara is quieter than Kyoto."},
		{"京都[きょうと]と 奈良[なら]と、どちらが 好[す]きですか。", "京都和奈良，你喜歡哪一個？", "Between Kyoto and Nara, which do you like better?"},
		{"どちらも 好[す]きです。", "兩個都喜歡。", "I like both."},
		{"一年[いちねん]の 中[なか]で 秋[あき]が 一番[いちばん] 好[す]きです。", "一年之中我最喜歡秋天。", "Out of the whole year, I like autumn the best."},
		{"秋[あき]は 夏[なつ]より 涼[すず]しいです。", "秋天比夏天涼爽。", "Autumn is cooler than summer."},
		{"日本料理[にほんりょうり]の 中[なか]で すき焼き[すきやき]が 一番[いちばん]おいしいです。", "日本料理之中，壽喜燒最好吃。", "Among Japanese dishes, sukiyaki is the most delicious."},
		{"ラーメンより すき焼き[すきやき]のほうが 好[す]きです。", "比起拉麵，我比較喜歡壽喜燒。", "I like sukiyaki better than ramen."},
	}},
}

// gradedArticles turns the passages into articles, failing on markup that
// leaves a sentence empty or a line without its translation.
func gradedArticles() ([]Article, error) {
	articles := make([]Article, 0, len(gradedTexts))
	for _, text := range gradedTexts {
		article := Article{
			ID: fmt.Sprintf("n5-%02d", text.Lesson), Title: text.Title, Authors: []string{},
			Categories: []string{text.Topic}, CategoriesEN: []string{text.TopicEN}, Lesson: text.Lesson,
			Names: text.Names,
		}
		chars := 0
		for _, line := range text.Lines {
			// ParseRuby leaves an empty segment between two ruby words.
			segments := slices.DeleteFunc(domain.ParseRuby(line.JA), func(s domain.RubySegment) bool { return s.Text == "" })
			plain := plainText(segments)
			if strings.TrimSpace(plain) == "" || strings.TrimSpace(line.ZH) == "" || strings.TrimSpace(line.EN) == "" {
				return nil, fmt.Errorf("graded text %d has an empty line", text.Lesson)
			}
			article.Sentences = append(article.Sentences, segments)
			article.Translations = append(article.Translations, line.ZH)
			article.TranslationsEN = append(article.TranslationsEN, line.EN)
			chars += utf8.RuneCountInString(plain)
		}
		article.Revision = articleRevision(article.Title, article.Sentences)
		article.Minutes = max(1, (chars+299)/300)
		articles = append(articles, article)
	}
	return articles, nil
}
