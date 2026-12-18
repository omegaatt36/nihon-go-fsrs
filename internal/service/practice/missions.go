package practice

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// The original expressions are examples for a scene, never answers to grade.
var missionTopics = map[string]struct{ words, pattern string }{
	"cafe":              {"コーヒー お茶 水 飲む 紅茶 牛乳 店 持ち帰り 注文する 砂糖 パン", "〜をください"},
	"convenience_store": {"コンビニ 弁当 お弁当 袋 温める お釣り 買う 払う お金 お箸 箸", "〜てもいいですか"},
	"directions":        {"駅 右 左 道 近い 遠い まっすぐ 曲がる 行く 前 後ろ 地図", "〜はどこですか"},
	"self_intro":        {"名前 私 日本 学生 先生 好き 大学 日本語 友達 国 人 仕事", "〜が好きです"},
	"weekend_plans":     {"週末 土曜日 日曜日 映画 会う 遊ぶ 明日 見る 時間 何時 公園 行く", "〜ませんか"},
	"shopping":          {"服 シャツ 買う 高い 安い 白い 赤い 大きい 小さい いくら 靴 色", "〜はありますか"},
	"train":             {"電車 駅 何時 切符 次 乗る 出る 時間 午前 午後 分 乗り場", "〜は何時に出ますか"},
}

type MissionTarget struct {
	DigestItem
	Due   bool
	score int
}

type Mission struct {
	ID      string
	Pattern string
	Targets []MissionTarget
	score   int
}

func (m Mission) Items() []DigestItem {
	items := make([]DigestItem, 0, len(m.Targets))
	for _, target := range m.Targets {
		items = append(items, target.DigestItem)
	}
	return items
}

// inBookBonus outweighs a due word, so a scene with words from the learner's
// textbook ranks first and its book words lead the targets.
const inBookBonus = 6

// Missions ranks scenes locally. A cold start rotates by the learner's day.
// Only loaded vocabulary can enter the confirmed Live review pipeline.
func (d *Digester) Missions(ctx context.Context, userID int64, now time.Time) []Mission {
	return d.MissionsFor(ctx, userID, now, nil)
}

// MissionsFor ranks scenes like Missions, preferring the words inBook holds:
// the item keys of the lessons the learner's textbook has reached. Words
// outside the book still fill a scene, so it never comes up empty.
func (d *Digester) MissionsFor(ctx context.Context, userID int64, now time.Time, inBook map[string]bool) []Mission {
	marks := d.scheduler.MarksFor(ctx, userID)
	due := map[string]bool{}
	if d.scheduler != nil && d.scheduler.repo != nil {
		for _, dir := range []domain.WordDirection{domain.WordKanjiReading, domain.WordReadingMeaning, domain.WordMeaningReading, domain.WordListening, domain.WordListeningWord} {
			rows, err := d.scheduler.repo.Due(ctx, userID, domain.ItemVocab, string(dir), now, 200)
			if err != nil {
				continue
			}
			for _, row := range rows {
				due[row.ItemKey] = true
			}
		}
	}
	misses := map[string]int{}
	if rows, err := d.scheduler.MostMissed(ctx, userID, domain.ItemVocab, 200); err == nil {
		for _, row := range rows {
			misses[row.ItemKey] = max(misses[row.ItemKey], row.Wrong)
		}
	}
	today := map[string]bool{}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if rows, err := d.scheduler.TouchedSince(ctx, userID, midnight); err == nil {
		for _, row := range rows {
			if row.ItemKind == domain.ItemVocab {
				today[row.ItemKey] = true
				misses[row.ItemKey] = max(misses[row.ItemKey], row.Wrong)
			}
		}
	}
	byWord := map[string][]string{}
	for key, w := range d.words {
		if marks[key] != domain.MarkKnown {
			byWord[w.Kanji] = append(byWord[w.Kanji], key)
		}
	}
	scenes := domain.RolePlayScenarios()
	plans := make([]Mission, 0, len(scenes))
	for i := range scenes {
		scene := scenes[(i+now.YearDay()-1)%len(scenes)]
		topic := missionTopics[scene.ID]
		m := Mission{ID: scene.ID, Pattern: topic.pattern, Targets: []MissionTarget{}}
		for _, word := range strings.Fields(topic.words) {
			for _, key := range byWord[word] {
				text, meaning, _ := d.describe(domain.ItemVocab, key)
				item := DigestItem{Key: key, Kind: domain.ItemVocab, Text: text, Meaning: meaning, Wrong: misses[key], Weak: marks[key] == domain.MarkWeak}
				score := min(4, item.Wrong)
				if item.Weak {
					score += 8
				}
				if due[key] {
					score += 5
				}
				if today[key] {
					score++
				}
				if inBook[key] {
					score += inBookBonus
				}
				m.Targets = append(m.Targets, MissionTarget{DigestItem: item, Due: due[key], score: score})
			}
		}
		sort.Slice(m.Targets, func(i, j int) bool {
			a, b := m.Targets[i], m.Targets[j]
			if a.score != b.score {
				return a.score > b.score
			}
			return a.Key < b.Key
		})
		m.Targets = m.Targets[:min(5, len(m.Targets))]
		for _, t := range m.Targets {
			m.score += t.score
		}
		plans = append(plans, m)
	}
	sort.SliceStable(plans, func(i, j int) bool { return plans[i].score > plans[j].score })
	return plans
}
