package jpcourse

import "unicode/utf8"

const orderVocabLevel = "N5"

var builtinStarters = wordSet(
	"すみません", "さようなら", "おじさん", "おばさん", "こちらこそ", "ごめんなさい", "そうです", "そうですか",
	"ありがとう", "どのくらい", "おめでとうございます", "おいくつ",
)

var builtinFillers = wordSet(
	"あげる", "これから", "どうして", "あそこ", "そして", "あまり", "どうぞ", "もらう", "りんご", "いいえ",
	"とても", "おいしい", "かかる", "よろしく", "どちら", "いくら",
)

func InOrderVocabulary(level, spelling string) bool {
	return level == orderVocabLevel && utf8.RuneCountInString(spelling) > 2 && IsKanaWord(spelling)
}

func OrderVocabulary(pack []VocabEntry) map[string]bool {
	out := make(map[string]bool, len(builtinStarters)+len(builtinFillers))
	same, spelled, heard := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, w := range pack {
		if InOrderVocabulary(w.Level, w.Kanji) {
			out[w.Kanji] = true
		}
		if w.Kanji == w.Kana {
			same[w.Kanji] = true
		}
		spelled[w.Kanji] = true
		for _, alt := range w.Alts {
			spelled[alt] = true
		}
		if w.Level == orderVocabLevel {
			heard[w.Kana] = true
		}
	}
	for w := range builtinStarters {
		if !same[w] {
			out[w] = true
		}
	}
	for w := range builtinFillers {
		if !spelled[w] && !heard[w] {
			out[w] = true
		}
	}
	return out
}
