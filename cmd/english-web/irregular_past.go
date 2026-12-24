package main

import "github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"

// irregularPast asks for the past tense of common irregular verbs. The wrong
// options are the forms beginners mix it up with. The English app brings this
// drill itself, so nothing about it is in the shared web package.
var irregularPast = practice.ChoiceDrill{
	Kind:    "irregular_past",
	Title:   "不規則動詞過去式",
	TitleEN: "Irregular Past Tense",
	Hint:    "選出這個動詞的過去式。",
	HintEN:  "Choose the past tense of this verb.",
	Badge:   "過",

	ListenHint:   "聽過去式，選出它是哪個動詞。",
	ListenHintEN: "Listen to the past tense and choose its verb.",
	Typed:        true,

	Items: []practice.ChoiceItem{
		pastOf("go", "去", "went", "went", "goed", "gone", "going"),
		pastOf("come", "來", "came", "keɪm", "comed", "comes", "coming"),
		pastOf("see", "看見", "saw", "sɔː", "seed", "seen", "sees"),
		pastOf("eat", "吃", "ate", "eɪt", "eated", "eaten", "eats"),
		pastOf("drink", "喝", "drank", "dræŋk", "drinked", "drunk", "drinks"),
		pastOf("take", "拿", "took", "tʊk", "taked", "taken", "takes"),
		pastOf("give", "給", "gave", "ɡeɪv", "gived", "given", "gives"),
		pastOf("get", "得到", "got", "ɡɑːt", "getted", "gotten", "gets"),
		pastOf("make", "做；製作", "made", "meɪd", "maked", "makes", "making"),
		pastOf("have", "有", "had", "hæd", "haved", "has", "having"),
		pastOf("do", "做", "did", "dɪd", "doed", "done", "does"),
		pastOf("say", "說", "said", "sed", "sayed", "says", "saying"),
		pastOf("tell", "告訴", "told", "toʊld", "telled", "tells", "telling"),
		pastOf("think", "想", "thought", "θɔːt", "thinked", "thinks", "thinking"),
		pastOf("buy", "買", "bought", "bɔːt", "buyed", "buys", "buying"),
		pastOf("bring", "帶來", "brought", "brɔːt", "bringed", "brang", "brings"),
		pastOf("teach", "教", "taught", "tɔːt", "teached", "teaches", "teaching"),
		pastOf("find", "找到", "found", "faʊnd", "finded", "finds", "finding"),
		pastOf("know", "知道", "knew", "nuː", "knowed", "known", "knows"),
		pastOf("write", "寫", "wrote", "roʊt", "writed", "written", "writes"),
		pastOf("speak", "說話", "spoke", "spoʊk", "speaked", "spoken", "speaks"),
		pastOf("run", "跑", "ran", "ræn", "runned", "runs", "running"),
		pastOf("sit", "坐", "sat", "sæt", "sitted", "sits", "sitting"),
		pastOf("leave", "離開", "left", "left", "leaved", "leaves", "leaving"),
	},
}

func pastOf(verb, meaning, past, ipa string, wrong ...string) practice.ChoiceItem {
	return practice.ChoiceItem{Key: verb, Prompt: verb + "（" + meaning + "）", Answer: past, Reading: ipa, Wrong: wrong}
}
