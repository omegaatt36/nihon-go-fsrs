package domain

// sentenceEnd anchors a blank pattern to the end of a sentence.
const sentenceEnd = `[。？！?!]$`

// Option sets shared by the points of one frame: each point's form is a wrong
// choice for its siblings, and the sentence's translation tells them apart.
var (
	copulaOptions    = []string{"です", "でした", "ではありません", "じゃありません", "ではありませんでした", "じゃありませんでした"}
	copulaAlike      = [][]string{{"ではありません", "じゃありません"}, {"ではありませんでした", "じゃありませんでした"}}
	politeOptions    = []string{"ます", "ません", "ました", "ませんでした"}
	inviteOptions    = []string{"ましょう", "ませんか", "ましょうか", "ました", "ます"}
	iAdjOptions      = []string{"いです", "くないです", "くありません", "かったです", "くなかったです", "くありませんでした"}
	iAdjAlike        = [][]string{{"くないです", "くありません"}, {"くなかったです", "くありませんでした"}}
	wantOptions      = []string{"たいです", "たくないです", "たくありません", "たかったです", "たくなかったです"}
	wantAlike        = [][]string{{"たくないです", "たくありません"}}
	teOptions        = []string{"ください", "います", "いました", "いません", "もいいです", "はいけません", "から"}
	naiOptions       = []string{"ないでください", "なくてもいいです", "なければなりません", "なければいけません", "なくてはいけません", "ないです"}
	naiAlike         = [][]string{{"なければなりません", "なければいけません", "なくてはいけません"}}
	taOptions        = []string{"ことがあります", "ことがありません", "ほうがいいです", "方がいいです", "ところです", "ばかりです"}
	taAlike          = [][]string{{"ほうがいいです", "方がいいです"}}
	existOptions     = []string{"あります", "ありません", "ありました", "います", "いません", "いました"}
	hoshiiOptions    = []string{"ほしいです", "ほしくないです", "ほしかったです", "欲しいです", "欲しくないです", "欲しかったです"}
	hoshiiAlike      = [][]string{{"ほしいです", "欲しいです"}, {"ほしくないです", "欲しくないです"}, {"ほしかったです", "欲しかったです"}}
	likeOptions      = []string{"好き", "すき", "嫌い", "きらい", "上手", "じょうず", "下手", "へた"}
	likeAlike        = [][]string{{"好き", "すき"}, {"嫌い", "きらい"}, {"上手", "じょうず"}, {"下手", "へた"}}
	conjOptions      = []string{"から", "ので", "が", "けど", "まで"}
	conjAlike        = [][]string{{"から", "ので"}, {"が", "けど"}}
	nounBefore       = []string{"名詞/一般", "名詞/固有名詞", "名詞/代名詞", "名詞/形容動詞語幹", "名詞/サ変接続", "名詞/副詞可能", "名詞/数", "名詞/接尾"}
	verbBefore       = []string{"動詞"}
	teBefore         = []string{"助詞/接続助詞"}
	particleBefore   = []string{"助詞"}
	auxBefore        = []string{"助動詞"}
	clauseEndBefore  = []string{"助動詞", "形容詞"}
	iAdjectiveBefore = []string{"形容詞"}
)

// StarterGrammar are JLPT N5 grammar points written for this project without
// any textbook or website as reference. Each keeps the same fixed format: a
// pattern, what it means and how it connects. Example sentences come from the
// open data pack (Tatoeba), never from this file.
var StarterGrammar = []OpenGrammarDef{
	{
		Key: "open-n5-desu", Level: LevelN5, Pattern: "N + です",
		EN:     GrammarText{"です (is)", "Says politely what something is.", "Put it after a noun or a な-adjective."},
		ZH:     GrammarText{"です（是）", "禮貌地說明某物是什麼。", "接在名詞或な形容詞後面。"},
		Blanks: []string{`(です)か?` + sentenceEnd}, Options: copulaOptions, Alike: copulaAlike, Before: nounBefore,
	},
	{
		Key: "open-n5-deshita", Level: LevelN5, Pattern: "N + でした",
		EN:     GrammarText{"でした (was)", "The past of です: something was so.", "Put it after a noun or a な-adjective."},
		ZH:     GrammarText{"でした（以前是）", "です的過去式：表示過去是那樣。", "接在名詞或な形容詞後面。"},
		Blanks: []string{`(でした)か?` + sentenceEnd}, Options: copulaOptions, Alike: copulaAlike, Before: nounBefore,
	},
	{
		Key: "open-n5-dewa-arimasen", Level: LevelN5, Pattern: "N + ではありません／じゃありません",
		EN:     GrammarText{"ではありません (is not)", "The negative of です. じゃ is the spoken form of では.", "Put it after a noun or a な-adjective."},
		ZH:     GrammarText{"ではありません（不是）", "です的否定。じゃ是では的口語說法。", "接在名詞或な形容詞後面。"},
		Blanks: []string{`(ではありません|じゃありません)か?` + sentenceEnd}, Options: copulaOptions, Alike: copulaAlike, Before: nounBefore,
	},
	{
		Key: "open-n5-dewa-arimasen-deshita", Level: LevelN5, Pattern: "N + ではありませんでした",
		EN:     GrammarText{"ではありませんでした (was not)", "The past negative of です.", "Put it after a noun or a な-adjective."},
		ZH:     GrammarText{"ではありませんでした（以前不是）", "です的過去否定。", "接在名詞或な形容詞後面。"},
		Blanks: []string{`(ではありませんでした|じゃありませんでした)か?` + sentenceEnd}, Options: copulaOptions, Alike: copulaAlike, Before: nounBefore,
	},
	{
		Key: "open-n5-masu", Level: LevelN5, Pattern: "V-ます",
		EN:     GrammarText{"ます (polite present)", "Says politely that someone does something, now, usually or soon.", "Put it after the verb's ます stem (食べ, 行き, し)."},
		ZH:     GrammarText{"ます（禮貌現在式）", "禮貌地說某人做某事，可指現在、習慣或不久的將來。", "接在動詞ます形語幹後（食べ、行き、し）。"},
		Blanks: []string{`(ます)か?` + sentenceEnd}, Options: politeOptions, Before: verbBefore,
	},
	{
		Key: "open-n5-masen", Level: LevelN5, Pattern: "V-ません",
		EN:     GrammarText{"ません (does not)", "The polite negative: someone does not do something.", "Put it after the verb's ます stem."},
		ZH:     GrammarText{"ません（不做）", "禮貌否定：某人不做某事。", "接在動詞ます形語幹後。"},
		Blanks: []string{`(ません)[。！]$`}, Options: politeOptions, Before: verbBefore,
	},
	{
		Key: "open-n5-mashita", Level: LevelN5, Pattern: "V-ました",
		EN:     GrammarText{"ました (did)", "The polite past: someone did something.", "Put it after the verb's ます stem."},
		ZH:     GrammarText{"ました（做了）", "禮貌過去式：某人做了某事。", "接在動詞ます形語幹後。"},
		Blanks: []string{`(ました)か?` + sentenceEnd}, Options: politeOptions, Before: verbBefore,
	},
	{
		Key: "open-n5-masen-deshita", Level: LevelN5, Pattern: "V-ませんでした",
		EN:     GrammarText{"ませんでした (did not)", "The polite past negative: someone did not do something.", "Put it after the verb's ます stem."},
		ZH:     GrammarText{"ませんでした（沒做）", "禮貌過去否定：某人沒有做某事。", "接在動詞ます形語幹後。"},
		Blanks: []string{`(ませんでした)か?` + sentenceEnd}, Options: politeOptions, Before: verbBefore,
	},
	{
		Key: "open-n5-mashou", Level: LevelN5, Pattern: "V-ましょう",
		EN:     GrammarText{"ましょう (let's)", "Suggests doing something together.", "Put it after the verb's ます stem."},
		ZH:     GrammarText{"ましょう（我們…吧）", "提議一起做某事。", "接在動詞ます形語幹後。"},
		Blanks: []string{`(ましょう)[。！!]$`}, Options: inviteOptions, Before: verbBefore,
	},
	{
		Key: "open-n5-masen-ka", Level: LevelN5, Pattern: "V-ませんか",
		EN:     GrammarText{"ませんか (won't you?)", "Invites someone politely by asking if they will not do it.", "Put it after the verb's ます stem."},
		ZH:     GrammarText{"ませんか（要不要…？）", "用否定疑問禮貌地邀請對方。", "接在動詞ます形語幹後。"},
		Blanks: []string{`(ませんか)[。？?]$`}, Options: inviteOptions, Before: verbBefore,
	},
	{
		Key: "open-n5-mashou-ka", Level: LevelN5, Pattern: "V-ましょうか",
		EN:     GrammarText{"ましょうか (shall we? / shall I?)", "Offers to do something, or asks if you should do it together.", "Put it after the verb's ます stem."},
		ZH:     GrammarText{"ましょうか（要我…嗎？／我們…好嗎？）", "主動提出幫忙，或詢問要不要一起做。", "接在動詞ます形語幹後。"},
		Blanks: []string{`(ましょうか)[。？?]$`}, Options: inviteOptions, Before: verbBefore,
	},
	{
		Key: "open-n5-i-adj-desu", Level: LevelN5, Pattern: "A-いです",
		EN:     GrammarText{"い-adjective + です", "Describes something politely in the present.", "Keep the adjective's final い and add です (高いです)."},
		ZH:     GrammarText{"い形容詞＋です", "禮貌地描述現在的狀態。", "保留形容詞的い再加です（高いです）。"},
		Blanks: []string{`(いです)か?` + sentenceEnd}, Options: iAdjOptions, Alike: iAdjAlike, Before: iAdjectiveBefore, Skip: `いいです`,
	},
	{
		Key: "open-n5-i-adj-kunai", Level: LevelN5, Pattern: "A-くないです",
		EN:     GrammarText{"い-adjective negative", "Says something is not so.", "Change the final い to くないです or くありません (高くないです). いい becomes よくない."},
		ZH:     GrammarText{"い形容詞否定", "表示不是那樣的狀態。", "把字尾い改成くないです或くありません（高くないです）。いい要變成よくない。"},
		Blanks: []string{`(くないです|くありません)か?` + sentenceEnd}, Options: iAdjOptions, Alike: iAdjAlike, Before: iAdjectiveBefore,
	},
	{
		Key: "open-n5-i-adj-katta", Level: LevelN5, Pattern: "A-かったです",
		EN:     GrammarText{"い-adjective past", "Says something was so.", "Change the final い to かったです (高かったです). いい becomes よかった."},
		ZH:     GrammarText{"い形容詞過去式", "表示過去是那樣的狀態。", "把字尾い改成かったです（高かったです）。いい要變成よかった。"},
		Blanks: []string{`(かったです)か?` + sentenceEnd}, Options: iAdjOptions, Alike: iAdjAlike, Before: iAdjectiveBefore,
	},
	{
		Key: "open-n5-i-adj-kunakatta", Level: LevelN5, Pattern: "A-くなかったです",
		EN:     GrammarText{"い-adjective past negative", "Says something was not so.", "Change the final い to くなかったです or くありませんでした."},
		ZH:     GrammarText{"い形容詞過去否定", "表示過去不是那樣的狀態。", "把字尾い改成くなかったです或くありませんでした。"},
		Blanks: []string{`(くなかったです|くありませんでした)か?` + sentenceEnd}, Options: iAdjOptions, Alike: iAdjAlike, Before: iAdjectiveBefore,
	},
	{
		Key: "open-n5-tai", Level: LevelN5, Pattern: "V-たいです",
		EN:     GrammarText{"たい (want to)", "Says what the speaker wants to do.", "Put たいです after the verb's ます stem (行きたいです)."},
		ZH:     GrammarText{"たい（想要做）", "表示說話者想做某事。", "在動詞ます形語幹後加たいです（行きたいです）。"},
		Blanks: []string{`(たいです)か?` + sentenceEnd}, Options: wantOptions, Alike: wantAlike, Before: verbBefore,
	},
	{
		Key: "open-n5-takunai", Level: LevelN5, Pattern: "V-たくないです",
		EN:     GrammarText{"たくない (don't want to)", "Says what the speaker does not want to do.", "Put たくないです or たくありません after the verb's ます stem."},
		ZH:     GrammarText{"たくない（不想做）", "表示說話者不想做某事。", "在動詞ます形語幹後加たくないです或たくありません。"},
		Blanks: []string{`(たくないです|たくありません)か?` + sentenceEnd}, Options: wantOptions, Alike: wantAlike, Before: verbBefore,
	},
	{
		Key: "open-n5-takatta", Level: LevelN5, Pattern: "V-たかったです",
		EN:     GrammarText{"たかった (wanted to)", "Says what the speaker wanted, or did not want, to do.", "Put たかったです or たくなかったです after the verb's ます stem."},
		ZH:     GrammarText{"たかった（當時想做）", "表示說話者過去想做或不想做某事。", "在動詞ます形語幹後加たかったです或たくなかったです。"},
		Blanks: []string{`(たかったです|たくなかったです)か?` + sentenceEnd}, Options: wantOptions, Alike: wantAlike, Before: verbBefore,
	},
	{
		Key: "open-n5-te-kudasai", Level: LevelN5, Pattern: "V-て + ください",
		EN:     GrammarText{"てください (please do)", "Asks someone politely to do something.", "Put ください after the verb's て form (書いてください)."},
		ZH:     GrammarText{"てください（請做）", "禮貌地請對方做某事。", "接在動詞て形後（書いてください）。"},
		Blanks: []string{`[てで](ください)[。！!]$`}, Options: teOptions, Before: teBefore, Skip: `ないでください`,
	},
	{
		Key: "open-n5-te-imasu", Level: LevelN5, Pattern: "V-て + います",
		EN:     GrammarText{"ています (is doing / is in a state)", "Says an action is going on, or a state that lasts (結婚しています).", "Put います after the verb's て form; いました for the past, いません for the negative."},
		ZH:     GrammarText{"ています（正在做／持續狀態）", "表示動作正在進行，或狀態持續（結婚しています）。", "接在動詞て形後；過去用いました，否定用いません。"},
		Blanks: []string{`[てで](います|いました|いません)か?` + sentenceEnd}, Options: teOptions, Before: teBefore,
	},
	{
		Key: "open-n5-te-mo-ii", Level: LevelN5, Pattern: "V-て + もいいです",
		EN:     GrammarText{"てもいいです (may)", "Gives or asks for permission; add か to ask.", "Put もいいです after the verb's て form (座ってもいいですか)."},
		ZH:     GrammarText{"てもいいです（可以做）", "表示允許，加か就是徵求同意。", "接在動詞て形後（座ってもいいですか）。"},
		Blanks: []string{`[てで](もいいです)か?` + sentenceEnd}, Options: teOptions, Before: teBefore,
	},
	{
		Key: "open-n5-te-wa-ikemasen", Level: LevelN5, Pattern: "V-て + はいけません",
		EN:     GrammarText{"てはいけません (must not)", "Says something is not allowed.", "Put はいけません after the verb's て form (入ってはいけません)."},
		ZH:     GrammarText{"てはいけません（不可以做）", "表示禁止做某事。", "接在動詞て形後（入ってはいけません）。"},
		Blanks: []string{`[てで](はいけません)` + sentenceEnd}, Options: teOptions, Before: teBefore,
	},
	{
		Key: "open-n5-te-kara", Level: LevelN5, Pattern: "V-て + から、…",
		EN:     GrammarText{"てから (after doing)", "Says one action happens after another is done.", "Put から after the first verb's て form, then the second action."},
		ZH:     GrammarText{"てから（做完…之後）", "表示做完前一個動作之後再做下一個。", "在第一個動詞て形後加から，再接後面的動作。"},
		Blanks: []string{`[てで](から)、`}, Options: teOptions, Before: teBefore,
	},
	{
		Key: "open-n5-naide-kudasai", Level: LevelN5, Pattern: "V-ない + でください",
		EN:     GrammarText{"ないでください (please don't)", "Asks someone politely not to do something.", "Put でください after the verb's ない form (書かないでください)."},
		ZH:     GrammarText{"ないでください（請不要做）", "禮貌地請對方不要做某事。", "接在動詞ない形後（書かないでください）。"},
		Blanks: []string{`(ないでください)[。！!]$`}, Options: naiOptions, Alike: naiAlike, Before: verbBefore,
	},
	{
		Key: "open-n5-nakute-mo-ii", Level: LevelN5, Pattern: "V-なくてもいいです",
		EN:     GrammarText{"なくてもいいです (don't have to)", "Says something is not necessary.", "Change the ない form's ない to なくてもいいです (行かなくてもいいです)."},
		ZH:     GrammarText{"なくてもいいです（不做也可以）", "表示不必做某事。", "把ない形的ない改成なくてもいいです（行かなくてもいいです）。"},
		Blanks: []string{`(なくてもいいです)か?` + sentenceEnd}, Options: naiOptions, Alike: naiAlike, Before: verbBefore,
	},
	{
		Key: "open-n5-nakereba-narimasen", Level: LevelN5, Pattern: "V-なければなりません",
		EN:     GrammarText{"なければなりません (must)", "Says something has to be done.", "Change the ない form's ない to なければなりません; なければいけません and なくてはいけません mean the same."},
		ZH:     GrammarText{"なければなりません（必須做）", "表示一定要做某事。", "把ない形的ない改成なければなりません；なければいけません、なくてはいけません意思相同。"},
		Blanks: []string{`(なければなりません|なければいけません|なくてはいけません)` + sentenceEnd}, Options: naiOptions, Alike: naiAlike, Before: verbBefore,
	},
	{
		Key: "open-n5-ta-koto-ga-aru", Level: LevelN5, Pattern: "V-た + ことがあります",
		EN:     GrammarText{"たことがあります (have done before)", "Talks about experience: something has happened at least once.", "Put ことがあります after the verb's た form; ことがありません for never."},
		ZH:     GrammarText{"たことがあります（曾經做過）", "表示經驗：至少做過一次。", "接在動詞た形後；沒做過用ことがありません。"},
		Blanks: []string{`[ただ](ことがあります|ことがありません)か?` + sentenceEnd}, Options: taOptions, Alike: taAlike, Before: auxBefore,
	},
	{
		Key: "open-n5-ta-hou-ga-ii", Level: LevelN5, Pattern: "V-た + ほうがいいです",
		EN:     GrammarText{"たほうがいいです (had better)", "Gives advice: it is better to do something.", "Put ほうがいいです after the verb's た form (休んだほうがいいです)."},
		ZH:     GrammarText{"たほうがいいです（最好做）", "給建議：最好做某事。", "接在動詞た形後（休んだほうがいいです）。"},
		Blanks: []string{`[ただ](ほうがいいです|方がいいです)よ?` + sentenceEnd}, Options: taOptions, Alike: taAlike, Before: auxBefore,
	},
	{
		Key: "open-n5-arimasu", Level: LevelN5, Pattern: "N が あります",
		EN:     GrammarText{"あります (there is, things)", "Says a thing or an event exists or is somewhere.", "Use it for things and plants; the noun takes が, or は when it is the topic."},
		ZH:     GrammarText{"あります（有／在，物品）", "表示物品或事件存在、位於某處。", "用於物品和植物；名詞後接が，當主題時接は。"},
		Blanks: []string{`[がはもに](あります|ありません|ありました)か?` + sentenceEnd}, Options: existOptions, Before: particleBefore,
	},
	{
		Key: "open-n5-imasu", Level: LevelN5, Pattern: "N が います",
		EN:     GrammarText{"います (there is, people and animals)", "Says a person or an animal exists or is somewhere.", "Use it for people and animals; the noun takes が, or は when it is the topic."},
		ZH:     GrammarText{"います（有／在，人和動物）", "表示人或動物存在、位於某處。", "用於人和動物；名詞後接が，當主題時接は。"},
		Blanks: []string{`[がはもに](います|いません|いました)か?` + sentenceEnd}, Options: existOptions, Before: particleBefore,
	},
	{
		Key: "open-n5-hoshii", Level: LevelN5, Pattern: "N が ほしいです",
		EN:     GrammarText{"ほしい (want a thing)", "Says the speaker wants something; it works like an い-adjective.", "Put the thing before が and end with ほしいです, ほしくないです or ほしかったです."},
		ZH:     GrammarText{"ほしい（想要某物）", "表示說話者想要某樣東西，變化方式和い形容詞一樣。", "東西後接が，再接ほしいです、ほしくないです或ほしかったです。"},
		Blanks: []string{`が(ほしいです|ほしくないです|ほしかったです|欲しいです|欲しくないです|欲しかったです)か?` + sentenceEnd}, Options: hoshiiOptions, Alike: hoshiiAlike, Before: particleBefore,
	},
	{
		Key: "open-n5-suki-jouzu", Level: LevelN5, Pattern: "N が 好き／上手です",
		EN:     GrammarText{"好き・嫌い・上手・下手", "Says what someone likes, dislikes, is good at or is bad at.", "The liked thing or skill takes が; these are な-adjectives, so end with です."},
		ZH:     GrammarText{"好き・嫌い・上手・下手", "表示喜歡、討厭、擅長或不擅長的事物。", "喜歡的東西或技能後接が；這些是な形容詞，後面接です。"},
		Blanks: []string{`が(好き|すき|嫌い|きらい|上手|じょうず|下手|へた)(?:です|だ|じゃ|では|な)`}, Options: likeOptions, Alike: likeAlike, Before: particleBefore,
	},
	{
		Key: "open-n5-kara-because", Level: LevelN5, Pattern: "…から、…",
		EN:     GrammarText{"から (because)", "Gives the reason first, then the result.", "Put から after a full clause (…ですから、…)."},
		ZH:     GrammarText{"から（因為）", "先說原因，再說結果。", "接在完整的句子後面（…ですから、…）。"},
		Blanks: []string{`(?:です|ます|でした|ました|た|だ|い)(から)、`}, Options: conjOptions, Alike: conjAlike, Before: clauseEndBefore,
	},
	{
		Key: "open-n5-ga-but", Level: LevelN5, Pattern: "…が、…",
		EN:     GrammarText{"が (but)", "Joins two clauses that contrast.", "Put が after the first polite clause (…ですが、…)."},
		ZH:     GrammarText{"が（但是）", "連接兩個意思相反的句子。", "接在第一個禮貌句後面（…ですが、…）。"},
		Blanks: []string{`(?:です|ます|でした|ました)(が)、`}, Options: conjOptions, Alike: conjAlike, Before: clauseEndBefore,
	},
}
