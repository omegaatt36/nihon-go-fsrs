package domain

// falseFriendNote says what a kanji spelling means in Chinese and in
// Japanese, in Traditional Chinese and in English. The notes are written for
// this project.
type falseFriendNote struct {
	zh, en string
}

// builtInFalseFriends are common N5 and N4 words whose kanji a Chinese reader
// would misread, keyed by their kanji spelling.
var builtInFalseFriends = map[string]falseFriendNote{
	"手紙":  {"中文的「手紙」是衛生紙；日文的手紙是信。", "In Chinese 手紙 is toilet paper; in Japanese it is a letter."},
	"勉強":  {"中文的「勉強」是不情願、硬撐；日文的勉強是唸書、學習。", "In Chinese 勉強 means reluctantly; in Japanese it means to study."},
	"大丈夫": {"中文的「大丈夫」是男子漢；日文的大丈夫是沒問題、不要緊。", "In Chinese 大丈夫 is a real man; in Japanese it means all right."},
	"丈夫":  {"中文的「丈夫」是先生、老公；日文的丈夫是結實、健康。", "In Chinese 丈夫 is a husband; in Japanese it means sturdy or healthy."},
	"汽車":  {"中文的「汽車」是轎車；日文的汽車是蒸汽火車。", "In Chinese 汽車 is a car; in Japanese it is a steam train."},
	"新聞":  {"中文的「新聞」是消息、報導；日文的新聞是報紙。", "In Chinese 新聞 is news; in Japanese it is a newspaper."},
	"床":   {"中文的「床」是睡覺的床；日文的床（ゆか）是地板。", "In Chinese 床 is a bed; in Japanese ゆか is the floor."},
	"走る":  {"中文的「走」多半是走路；日文的走る是跑。", "In Chinese 走 usually means to walk; in Japanese 走る means to run."},
	"怪我":  {"中文的「怪我」是怪罪我；日文的怪我是受傷。", "In Chinese 怪我 means to blame me; in Japanese it is an injury."},
	"階段":  {"中文的「階段」是時期、步驟；日文的階段是樓梯。", "In Chinese 階段 is a stage or phase; in Japanese it is a staircase."},
	"工夫":  {"中文的「工夫」是時間、精力；日文的工夫是想辦法、下功夫設計。", "In Chinese 工夫 is time or effort; in Japanese it is a clever idea or device."},
	"人間":  {"中文的「人間」是人世；日文的人間是人、人類。", "In Chinese 人間 is the human world; in Japanese it is a human being."},
	"留守":  {"中文的「留守」是留下來看守；日文的留守是不在家。", "In Chinese 留守 means to stay behind on guard; in Japanese it means to be away from home."},
	"迷惑":  {"中文的「迷惑」是困惑；日文的迷惑是麻煩、打擾別人。", "In Chinese 迷惑 means puzzled; in Japanese it is a nuisance to others."},
	"一番":  {"中文的「一番」是一番、一陣子；日文的一番是第一、最。", "In Chinese 一番 means a bout of something; in Japanese it means first or most."},
	"先生":  {"中文的「先生」是先生、丈夫；日文的先生是老師、醫生等受尊敬的人。", "In Chinese 先生 is Mr. or a husband; in Japanese it is a teacher, doctor or other respected person."},
	"大家":  {"中文的「大家」是所有人；日文的大家（おおや）是房東。", "In Chinese 大家 is everyone; in Japanese おおや is a landlord."},
	"高校":  {"中文的「高校」是大學；日文的高校是高中。", "In Chinese 高校 is a university; in Japanese it is a senior high school."},
	"結構":  {"中文的「結構」是構造；日文的結構是相當、不錯、不用了。", "In Chinese 結構 is a structure; in Japanese it means quite, fine or no thank you."},
	"約束":  {"中文的「約束」是限制、管束；日文的約束是約定、承諾。", "In Chinese 約束 means to restrain; in Japanese it is a promise or appointment."},
	"娘":   {"中文的「娘」常指母親或年輕女子；日文的娘是女兒。", "In Chinese 娘 often means mother or a young woman; in Japanese it is a daughter."},
	"我慢":  {"中文的「我慢」是傲慢；日文的我慢是忍耐。", "In Chinese 我慢 means arrogance; in Japanese it means to put up with something."},
}

// IsFalseFriend reports whether w carries a false-friend note.
func (w Word) IsFalseFriend() bool {
	return w.FalseFriend != "" || w.FalseFriendEN != ""
}

// MarkFalseFriends returns words with the built-in note filled in on each word
// whose kanji spelling is a known false friend. A word that brings its own
// note, such as from a Data Pack, keeps it. words is not modified.
func MarkFalseFriends(words []Word) []Word {
	if len(words) == 0 {
		return words
	}
	out := make([]Word, len(words))
	for i, w := range words {
		if note, ok := builtInFalseFriends[w.Kanji]; ok && !w.IsFalseFriend() && w.HasKanji() {
			w.FalseFriend, w.FalseFriendEN = note.zh, note.en
		}
		out[i] = w
	}
	return out
}
