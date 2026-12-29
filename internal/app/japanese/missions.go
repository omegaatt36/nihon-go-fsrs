package japanese

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

var missionTopics = map[string]practice.MissionTopic{
	"cafe":              {Words: "コーヒー お茶 水 飲む 紅茶 牛乳 店 持ち帰り 注文する 砂糖 パン", Pattern: "〜をください"},
	"convenience_store": {Words: "コンビニ 弁当 お弁当 袋 温める お釣り 買う 払う お金 お箸 箸", Pattern: "〜てもいいですか"},
	"directions":        {Words: "駅 右 左 道 近い 遠い まっすぐ 曲がる 行く 前 後ろ 地図", Pattern: "〜はどこですか"},
	"self_intro":        {Words: "名前 私 日本 学生 先生 好き 大学 日本語 友達 国 人 仕事", Pattern: "〜が好きです"},
	"weekend_plans":     {Words: "週末 土曜日 日曜日 映画 会う 遊ぶ 明日 見る 時間 何時 公園 行く", Pattern: "〜ませんか"},
	"shopping":          {Words: "服 シャツ 買う 高い 安い 白い 赤い 大きい 小さい いくら 靴 色", Pattern: "〜はありますか"},
	"train":             {Words: "電車 駅 何時 切符 次 乗る 出る 時間 午前 午後 分 乗り場", Pattern: "〜は何時に出ますか"},
}

func describeKana() practice.Describe {
	both := make(map[string]string, len(domain.All))
	for _, k := range domain.All {
		both[k.ItemKey()] = k.Hiragana + "・" + k.Katakana
	}
	return func(kind study.ItemKind, key string) (string, bool) {
		if kind != domain.ItemKana {
			return "", false
		}
		text, ok := both[key]
		return text, ok
	}
}
