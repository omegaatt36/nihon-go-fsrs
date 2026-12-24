package domain

import "strings"

// MergeVocabulary returns primary followed by fallback entries whose ItemKey is
// not already present in primary. Primary wins on duplicate keys so an external
// data pack keeps its audio and examples when both contain the same word.
func MergeVocabulary(primary, fallback []Word) []Word {
	out := make([]Word, 0, len(primary)+len(fallback))
	seen := make(map[string]bool, len(primary))
	for _, w := range primary {
		seen[w.ItemKey()] = true
		out = append(out, w)
	}
	for _, w := range fallback {
		if !seen[w.ItemKey()] {
			seen[w.ItemKey()] = true
			out = append(out, w)
		}
	}
	return out
}

// StarterWords are built-in beginner-to-intermediate words that ship with the
// binary so vocabulary, verb, and adjective drills work out of the box without
// an external data pack. Glosses use the "[tag]..." POS format so the verb and
// adjective drills classify them, with a Chinese and an English gloss written
// for this project. They carry no audio clip, so the listening
// direction skips them and browser speech synthesis provides fallback audio.
var StarterWords = []Word{
	// N5
	extra("あの人", "あのひと", "[代]那個人", "that person", LevelN5),
	extra("あの方", "あのかた", "[代]那一位（禮貌說法）", "that person (polite)", LevelN5),
	extra("病院", "びょういん", "[名]醫院", "hospital", LevelN5),
	extra("イギリス", "イギリス", "[名]英國", "the United Kingdom, Britain", LevelN5),
	extra("何歳", "なんさい", "[代]幾歲", "how old", LevelN5),
	extra("おいくつ", "おいくつ", "[代]幾歲（禮貌說法）；幾個", "how old (polite); how many", LevelN5),
	extra("はい", "はい", "[感]是，對", "yes", LevelN5),
	extra("初めまして", "はじめまして", "[寒暄]初次見面", "nice to meet you (on first meeting)", LevelN5),
	extra("すみません", "すみません", "[寒暄]對不起，不好意思", "excuse me; I'm sorry", LevelN5),
	extra("よろしくお願いします", "よろしくおねがいします", "[寒暄]請多指教，麻煩您了", "nice to meet you; thank you in advance", LevelN5),
	extra("そうです", "そうです", "[連語]是的，沒錯", "that's right", LevelN5),
	extra("そうですか", "そうですか", "[連語]這樣啊，是嗎", "I see; is that so?", LevelN5),
	extra("ノート", "ノート", "[名]筆記本", "notebook", LevelN5),
	extra("お手洗い", "おてあらい", "[名]洗手間，廁所", "restroom, toilet", LevelN5),
	extra("何階", "なんがい", "[代]幾樓", "which floor", LevelN5),
	extra("働く", "はたらく", "[自動1]工作", "to work", LevelN5),
	extra("始まる", "はじまる", "[自動1]開始", "to start, to begin (by itself)", LevelN5),
	extra("明後日", "あさって", "[名]後天", "the day after tomorrow", LevelN5),
	extra("昼", "ひる", "[名]中午；白天", "noon; daytime", LevelN5),
	extra("今晩", "こんばん", "[名]今晚", "this evening, tonight", LevelN5),
	extra("毎晩", "まいばん", "[名]每天晚上", "every night", LevelN5),
	extra("何曜日", "なんようび", "[代]星期幾", "what day of the week", LevelN5),
	extra("毎月", "まいつき", "[名]每個月", "every month", LevelN5),
	extra("毎年", "まいとし", "[名]每年", "every year", LevelN5),
	extra("飛行機", "ひこうき", "[名]飛機", "airplane", LevelN5),
	extra("バス", "バス", "[名]公車，巴士", "bus", LevelN5),
	extra("何月", "なんがつ", "[代]幾月", "what month", LevelN5),
	extra("何日", "なんにち", "[代]幾號；幾天", "what day of the month; how many days", LevelN5),
	extra("食べる", "たべる", "[他動2]吃", "to eat", LevelN5),
	extra("飲む", "のむ", "[他動1]喝；吃（藥）", "to drink; to take (medicine)", LevelN5),
	extra("夕べ", "ゆうべ", "[名]昨晚", "last night", LevelN5),
	extra("お父さん", "おとうさん", "[名]父親，爸爸（尊稱）", "father (polite)", LevelN5),
	extra("お母さん", "おかあさん", "[名]母親，媽媽（尊稱）", "mother (polite)", LevelN5),
	extra("お酒", "おさけ", "[名]酒（較禮貌）", "alcohol, sake (polite)", LevelN5),
	extra("ビール", "ビール", "[名]啤酒", "beer", LevelN5),
	extra("晩ご飯", "ばんごはん", "[名]晚餐", "dinner", LevelN5),
	extra("お金", "おかね", "[名]錢", "money", LevelN5),
	extra("人", "ひと", "[名]人", "person", LevelN5),
	extra("花", "はな", "[名]花", "flower", LevelN5),
	extra("箸", "はし", "[名]筷子", "chopsticks", LevelN5),
	extra("ありがとう", "ありがとう", "[寒暄]謝謝", "thank you", LevelN5),
	extra("さようなら", "さようなら", "[寒暄]再見", "goodbye", LevelN5),
	extra("低い", "ひくい", "[イ形]低的，矮的", "low; short (in height)", LevelN5),
	extra("暇", "ひま", "[ナ形]空閒，有空", "free, not busy", LevelN5),
	extra("平仮名", "ひらがな", "[名]平假名", "hiragana", LevelN5),
	extra("日", "ひ", "[名]日子；太陽", "day; the sun", LevelN5),
	extra("左", "ひだり", "[名]左邊", "left", LevelN5),
	extra("本屋", "ほんや", "[名]書店", "bookstore", LevelN5),
	extra("箱", "はこ", "[名]箱子，盒子", "box", LevelN5),
	extra("お兄さん", "おにいさん", "[名]哥哥（尊稱）", "older brother (polite)", LevelN5),
	extra("お姉さん", "おねえさん", "[名]姊姊（尊稱）", "older sister (polite)", LevelN5),
	extra("弟さん", "おとうとさん", "[名]（別人的）弟弟", "(someone else's) younger brother", LevelN5),
	extra("妹さん", "いもうとさん", "[名]（別人的）妹妹", "(someone else's) younger sister", LevelN5),
	extra("何人", "なんにん", "[代]幾個人", "how many people", LevelN5),
	extra("何台", "なんだい", "[代]幾台，幾輛", "how many (cars, machines)", LevelN5),
	extra("何枚", "なんまい", "[代]幾張，幾件", "how many (flat things)", LevelN5),
	extra("何冊", "なんさつ", "[代]幾本", "how many (books)", LevelN5),
	extra("何本", "なんぼん", "[代]幾支，幾瓶", "how many (long things, bottles)", LevelN5),
	extra("何杯", "なんばい", "[代]幾杯，幾碗", "how many (cups, bowls)", LevelN5),
	extra("何個", "なんこ", "[代]幾個", "how many (small things)", LevelN5),
	extra("何匹", "なんびき", "[代]幾隻", "how many (small animals)", LevelN5),
	extra("どのくらい", "どのくらい", "[副]大約多少，多久", "about how much; how long", LevelN5),
	extra("一時間", "いちじかん", "[名]一個小時", "one hour", LevelN5),
	extra("一週間", "いっしゅうかん", "[名]一個星期", "one week", LevelN5),
	extra("一か月", "いっかげつ", "[名]一個月", "one month", LevelN5),
	extra("パン", "パン", "[名]麵包", "bread", LevelN5),
	extra("春", "はる", "[名]春天", "spring", LevelN5),
	extra("晴れ", "はれ", "[名]晴天", "sunny weather", LevelN5),
	extra("入る", "はいる", "[自動1]進入；加入", "to enter; to join", LevelN5),
	extra("話す", "はなす", "[他動1]說，講", "to speak, to talk", LevelN5),
	extra("乗る", "のる", "[自動1]搭乘，騎", "to ride, to get on", LevelN5),
	extra("鼻", "はな", "[名]鼻子", "nose", LevelN5),
	extra("歯", "は", "[名]牙齒", "tooth", LevelN5),
	extra("飲み物", "のみもの", "[名]飲料", "drink, beverage", LevelN5),
	extra("母", "はは", "[名]（自己的）母親", "(my own) mother", LevelN5),
	extra("番号", "ばんごう", "[名]號碼", "number", LevelN5),
	extra("お風呂", "おふろ", "[名]浴缸；洗澡", "bath", LevelN5),
	extra("速い", "はやい", "[イ形]快的，迅速的", "fast", LevelN5),
	extra("早い", "はやい", "[イ形]早的", "early", LevelN5),
	extra("テスト", "テスト", "[名]測驗，考試", "test, quiz", LevelN5),
	extra("ピアノ", "ピアノ", "[名]鋼琴", "piano", LevelN5),
	extra("登る", "のぼる", "[自動1]爬，登", "to climb", LevelN5),
	extra("二十歳", "はたち", "[名]二十歲", "twenty years old", LevelN5),
	extra("パーティー", "パーティー", "[名]派對，宴會", "party", LevelN5),
	extra("お休みなさい", "おやすみなさい", "[寒暄]晚安", "good night", LevelN5),
	extra("履く", "はく", "[他動1]穿（鞋子、褲子）", "to wear (shoes, trousers)", LevelN5),
	extra("赤い", "あかい", "[イ形]紅色的", "red", LevelN5),
	extra("おめでとうございます", "おめでとうございます", "[寒暄]恭喜", "congratulations", LevelN5),
	extra("引く", "ひく", "[他動1]拉；查（字典）；得（感冒）", "to pull; to look up (a word); to catch (a cold)", LevelN5),
	extra("お湯", "おゆ", "[名]熱水", "hot water", LevelN5),
	extra("病気", "びょうき", "[名]病，疾病", "illness, sickness", LevelN5),
	extra("おじさん", "おじさん", "[名]叔叔，伯伯；大叔", "uncle; middle-aged man", LevelN5),
	extra("おばさん", "おばさん", "[名]阿姨，伯母；大嬸", "aunt; middle-aged woman", LevelN5),
	extra("ビデオ", "ビデオ", "[名]錄影帶；影片", "video", LevelN5),
	extra("走る", "はしる", "[自動1]跑", "to run", LevelN5),
	extra("お皿", "おさら", "[名]盤子", "plate, dish", LevelN5),
	extra("後で", "あとで", "[副]等一下，之後", "later", LevelN5),
	extra("始める", "はじめる", "[他動2]開始", "to start, to begin (something)", LevelN5),
	extra("晴れる", "はれる", "[自動2]放晴", "to clear up (weather)", LevelN5),
	extra("東", "ひがし", "[名]東方，東邊", "east", LevelN5),
	extra("こちらこそ", "こちらこそ", "[寒暄]我才是，彼此彼此", "likewise; the pleasure is mine", LevelN5),
	extra("キロ", "キロ", "[名]公斤；公里", "kilogram; kilometer", LevelN5),
	extra("私たち", "わたしたち", "[代]我們", "we, us", LevelN5),
	extra("コート", "コート", "[名]大衣", "coat", LevelN5),
	extra("スカート", "スカート", "[名]裙子", "skirt", LevelN5),
	extra("ごめんなさい", "ごめんなさい", "[寒暄]對不起", "I'm sorry", LevelN5),
	extra("もう一度", "もういちど", "[副]再一次", "once more", LevelN5),
	extra("半分", "はんぶん", "[名]一半", "half", LevelN5),

	// N4
	extra("イタリア", "イタリア", "[名]義大利", "Italy", LevelN4),
	extra("ドイツ", "ドイツ", "[名]德國", "Germany", LevelN4),
	extra("フランス", "フランス", "[名]法國", "France", LevelN4),
	extra("タイ", "タイ", "[名]泰國", "Thailand", LevelN4),
	extra("韓国", "かんこく", "[名]韓國", "South Korea", LevelN4),
	extra("中国", "ちゅうごく", "[名]中國", "China", LevelN4),
	extra("ロシア", "ロシア", "[名]俄羅斯", "Russia", LevelN4),
	extra("携帯", "けいたい", "[名]手機", "mobile phone", LevelN4),
	extra("バイク", "バイク", "[名]機車", "motorcycle, scooter", LevelN4),
	extra("レポート", "レポート", "[名]報告", "report, paper", LevelN4),
	extra("パソコン", "パソコン", "[名]個人電腦", "personal computer", LevelN4),
	extra("はさみ", "はさみ", "[名]剪刀", "scissors", LevelN4),
	extra("花屋", "はなや", "[名]花店", "flower shop", LevelN4),
	extra("何頭", "なんとう", "[代]幾頭", "how many (large animals)", LevelN4),
	extra("どちらも", "どちらも", "[副]兩個都", "both", LevelN4),
	extra("花見", "はなみ", "[名]賞花", "cherry-blossom viewing", LevelN4),
	extra("お疲れ様", "おつかれさま", "[寒暄]辛苦了", "thanks for your hard work", LevelN4),
	extra("乗り換える", "のりかえる", "[他動2]轉乘，換車", "to change (trains, buses), to transfer", LevelN4),
	extra("払う", "はらう", "[他動1]付錢，支付", "to pay", LevelN4),
	extra("びっくり", "びっくり", "[副•自動3]吃驚，嚇一跳", "surprised, startled", LevelN4),
	extra("馬", "うま", "[名]馬", "horse", LevelN4),
	extra("豚", "ぶた", "[名]豬", "pig", LevelN4),
	extra("鶏", "にわとり", "[名]雞", "chicken", LevelN4),
	extra("聴く", "きく", "[他動1]聽（音樂等）", "to listen (to music, etc.)", LevelN4),
	extra("おかげさまで", "おかげさまで", "[寒暄]託您的福", "thanks to you (I'm fine)", LevelN4),
	extra("俺", "おれ", "[代]我（男性自稱，較隨便）", "I, me (casual, mostly men)", LevelN4),
	extra("連れていく", "つれていく", "[他動1]帶（人）去", "to take (someone) along", LevelN4),
	extra("連れてくる", "つれてくる", "[他動3]帶（人）來", "to bring (someone) along", LevelN4),
	extra("作り方", "つくりかた", "[名]做法", "how to make, recipe", LevelN4),
	extra("持っていく", "もっていく", "[他動1]帶（東西）去", "to take (something) along", LevelN4),
	extra("持ってくる", "もってくる", "[他動3]帶（東西）來", "to bring (something)", LevelN4),
	extra("捜す", "さがす", "[他動1]尋找（失物、人）", "to look for (something lost, someone)", LevelN4),
	extra("豆腐", "とうふ", "[名]豆腐", "tofu", LevelN4),
	extra("息子さん", "むすこさん", "[名]（別人的）兒子", "(someone else's) son", LevelN4),
	extra("娘さん", "むすめさん", "[名]（別人的）女兒", "(someone else's) daughter", LevelN4),
	extra("熱", "ねつ", "[名]發燒；熱度", "fever; heat", LevelN4),
	extra("使い方", "つかいかた", "[名]用法", "how to use", LevelN4),
	extra("用事", "ようじ", "[名]（要辦的）事情", "errand, something to do", LevelN4),
	extra("パン屋", "パンや", "[名]麵包店", "bakery", LevelN4),
	extra("もう少し", "もうすこし", "[副]再一點，稍微", "a little more", LevelN4),
	extra("貼る", "はる", "[他動1]貼", "to stick, to paste", LevelN4),
	extra("実は", "じつは", "[副]其實，老實說", "actually, to tell the truth", LevelN4),
	extra("小学校", "しょうがっこう", "[名]小學", "elementary school", LevelN4),
	extra("値段", "ねだん", "[名]價格", "price", LevelN4),
	extra("混む", "こむ", "[自動1]擁擠", "to be crowded", LevelN4),
	extra("太陽", "たいよう", "[名]太陽", "the sun", LevelN4),
	extra("場所", "ばしょ", "[名]地點，場所", "place, location", LevelN4),
	extra("説明書", "せつめいしょ", "[名]說明書", "instructions, manual", LevelN4),
	extra("丸", "まる", "[名]圓圈", "circle", LevelN4),
	extra("おしゃべり", "おしゃべり", "[名]聊天；話多的人", "chat; chatterbox", LevelN4),
	extra("葉", "は", "[名]葉子", "leaf", LevelN4),
	extra("いえいえ", "いえいえ", "[感]不不，哪裡", "no, no; not at all", LevelN4),
	extra("お願い", "おねがい", "[名]請求，拜託", "request, favor", LevelN4),
	extra("運ぶ", "はこぶ", "[他動1]搬運", "to carry", LevelN4),
	extra("何度も", "なんども", "[副]好幾次", "many times", LevelN4),
	extra("お知らせ", "おしらせ", "[名]通知", "notice, announcement", LevelN4),
	extra("測る", "はかる", "[他動1]測量", "to measure", LevelN4),
	extra("長さ", "ながさ", "[名]長度", "length", LevelN4),
	extra("重さ", "おもさ", "[名]重量", "weight", LevelN4),
	extra("高さ", "たかさ", "[名]高度", "height", LevelN4),
	extra("お寺", "おてら", "[名]寺廟", "temple", LevelN4),
	extra("パスポート", "パスポート", "[名]護照", "passport", LevelN4),
	extra("必要", "ひつよう", "[名•ナ形]必要，需要", "necessity; necessary", LevelN4),
	extra("眠る", "ねむる", "[自動1]睡覺", "to sleep, to fall asleep", LevelN4),
	extra("濡れる", "ぬれる", "[自動2]淋濕，弄濕", "to get wet", LevelN4),
	extra("Tシャツ", "ティーシャツ", "[名]T恤", "T-shirt", LevelN4),
	extra("ガラス", "ガラス", "[名]玻璃", "glass (the material)", LevelN4),
	extra("場合", "ばあい", "[名]場合，情況", "case, situation", LevelN4),
	extra("帰ってくる", "かえってくる", "[自動3]回來", "to come back", LevelN4),
	extra("申し訳ございません", "もうしわけございません", "[寒暄]非常抱歉", "I'm very sorry (formal)", LevelN4),
	extra("お待たせしました", "おまたせしました", "[寒暄]讓您久等了", "sorry to keep you waiting", LevelN4),
	extra("棚", "たな", "[名]架子", "shelf", LevelN4),
	extra("番組", "ばんぐみ", "[名]節目", "program (TV, radio)", LevelN4),
	extra("気に入る", "きにいる", "[自動1]喜歡，中意", "to like, to be pleased with", LevelN4),
	extra("奥様", "おくさま", "[名]夫人，太太（尊稱）", "(someone else's) wife (polite)", LevelN4),
	extra("お客様", "おきゃくさま", "[名]客人，顧客（尊稱）", "guest, customer (polite)", LevelN4),
	extra("存じる", "ぞんじる", "[他動2]知道，認為（謙讓語）", "to know; to think (humble)", LevelN4),
	extra("拝見", "はいけん", "[名•他動3]看，拜讀（謙讓語）", "seeing, looking at (humble)", LevelN4),
	extra("お目にかかる", "おめにかかる", "[自動1]見面（謙讓語）", "to meet (humble)", LevelN4),

	// N3
	extra("職業", "しょくぎょう", "[名]職業", "occupation", LevelN3),
	extra("研究者", "けんきゅうしゃ", "[名]研究人員", "researcher", LevelN3),
	extra("雑巾", "ぞうきん", "[名]抹布", "cleaning cloth, rag", LevelN3),
	extra("蛙", "かえる", "[名]青蛙", "frog", LevelN3),
	extra("キス", "キス", "[名•自動3]親吻", "kiss", LevelN3),
	extra("診る", "みる", "[他動2]看（病），診察", "to examine (a patient)", LevelN3),
	extra("犯人", "はんにん", "[名]犯人", "criminal, culprit", LevelN3),
	extra("トンネル", "トンネル", "[名]隧道", "tunnel", LevelN3),
	extra("芸能人", "げいのうじん", "[名]藝人", "entertainer, celebrity", LevelN3),
	extra("店長", "てんちょう", "[名]店長", "store manager", LevelN3),
	extra("開店", "かいてん", "[名•自他動3]開店，開張", "opening a store; opening for the day", LevelN3),
	extra("夜食", "やしょく", "[名]宵夜", "late-night snack", LevelN3),
	extra("もしかしたら", "もしかしたら", "[副]說不定，也許", "perhaps, maybe", LevelN3),
	extra("スマートフォン", "スマートフォン", "[名]智慧型手機", "smartphone", LevelN3),
	extra("取れる", "とれる", "[自動2]脫落；能取得", "to come off; to be obtainable", LevelN3),
	extra("降ろす", "おろす", "[他動1]放下；讓（人）下車", "to take down; to drop off (a passenger)", LevelN3),
	extra("おかず", "おかず", "[名]配菜", "side dish", LevelN3),
}

func extra(kanji, kana, simple, english string, level JLPTLevel) Word {
	tag, _, _ := strings.Cut(strings.TrimPrefix(simple, "["), "]")
	return Word{
		Kanji:    kanji,
		Kana:     kana,
		Simple:   simple,
		SimpleEN: "[" + englishTags(tag, kana) + "] " + english,
		English:  english,
		Level:    level,
	}
}

// englishTags rewrites a starter word's Chinese POS tag in the English tokens
// that cmd/pack-jmdict writes for an English pack, so both read alike in the
// English interface. A tag it does not know maps to "", which tests reject.
func englishTags(tag, kana string) string {
	var out []string
	for part := range strings.SplitSeq(tag, "•") {
		switch part {
		case "名":
			out = append(out, "n")
		case "代":
			out = append(out, "pron")
		case "副":
			out = append(out, "adv")
		case "連體":
			out = append(out, "adj-pn")
		case "接續":
			out = append(out, "conj")
		case "感":
			out = append(out, "int")
		case "寒暄", "連語":
			out = append(out, "exp")
		case "イ形":
			out = append(out, "i-adj")
		case "ナ形":
			out = append(out, "na-adj")
		case "自動1", "他動1":
			out = append(out, "v5", transitivity(part))
		case "自動2", "他動2":
			out = append(out, "v1", transitivity(part))
		case "自動3", "他動3", "自他動3":
			switch {
			case len(out) > 0:
				// A noun or adverb taking する (拝見, びっくり), tagged like JMdict's vs.
				out = append(out, "suru")
			case strings.HasSuffix(kana, "くる"):
				out = append(out, "vk", transitivity(part))
			default:
				out = append(out, "vs-i", transitivity(part))
			}
		default:
			return ""
		}
	}
	return strings.Join(out, "・")
}

func transitivity(tag string) string {
	if strings.HasPrefix(tag, "他") {
		return "vt"
	}
	return "vi"
}
