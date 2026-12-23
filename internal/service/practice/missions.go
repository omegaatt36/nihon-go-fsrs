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
	sig := d.wordSignals(ctx, userID, now)
	byWord := map[string][]string{}
	for key, w := range d.words {
		if sig.marks[key] != domain.MarkKnown {
			byWord[w.Kanji] = append(byWord[w.Kanji], key)
		}
	}
	scenes := domain.RolePlayScenarios()
	plans := make([]Mission, 0, len(scenes))
	for i := range scenes {
		scene := scenes[(i+now.YearDay()-1)%len(scenes)]
		topic := missionTopics[scene.ID]
		m := Mission{ID: scene.ID, Pattern: topic.pattern, Targets: []MissionTarget{}}
		for word := range strings.FieldsSeq(topic.words) {
			for _, key := range byWord[word] {
				m.Targets = append(m.Targets, d.target(sig, key, inBook))
			}
		}
		rankTargets(m.Targets)
		m.Targets = m.Targets[:min(5, len(m.Targets))]
		for _, t := range m.Targets {
			m.score += t.score
		}
		plans = append(plans, m)
	}
	sort.SliceStable(plans, func(i, j int) bool { return plans[i].score > plans[j].score })
	return plans
}

// wordSignals is what ranks a word as a speaking target: the learner's marks,
// the words due now, each word's most misses, and the words practised today.
type wordSignals struct {
	marks  map[string]string
	due    map[string]bool
	misses map[string]int
	today  map[string]bool
}

func (d *Digester) wordSignals(ctx context.Context, userID int64, now time.Time) wordSignals {
	sig := wordSignals{marks: d.scheduler.MarksFor(ctx, userID), due: map[string]bool{}, misses: map[string]int{}, today: map[string]bool{}}
	if d.scheduler != nil && d.scheduler.repo != nil {
		for _, dir := range []domain.WordDirection{domain.WordKanjiReading, domain.WordReadingMeaning, domain.WordMeaningReading, domain.WordListening, domain.WordListeningWord} {
			rows, err := d.scheduler.repo.Due(ctx, userID, domain.ItemVocab, string(dir), now, 200)
			if err != nil {
				continue
			}
			for _, row := range rows {
				sig.due[row.ItemKey] = true
			}
		}
	}
	if rows, err := d.scheduler.MostMissed(ctx, userID, domain.ItemVocab, 200); err == nil {
		for _, row := range rows {
			sig.misses[row.ItemKey] = max(sig.misses[row.ItemKey], row.Wrong)
		}
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if rows, err := d.scheduler.TouchedSince(ctx, userID, midnight); err == nil {
		for _, row := range rows {
			if row.ItemKind == domain.ItemVocab {
				sig.today[row.ItemKey] = true
				sig.misses[row.ItemKey] = max(sig.misses[row.ItemKey], row.Wrong)
			}
		}
	}
	return sig
}

func (d *Digester) target(sig wordSignals, key string, inBook map[string]bool) MissionTarget {
	text, meaning, _ := d.Describe(domain.ItemVocab, key)
	item := DigestItem{Key: key, Kind: domain.ItemVocab, Text: text, Meaning: meaning, Wrong: sig.misses[key], Weak: sig.marks[key] == domain.MarkWeak}
	score := min(4, item.Wrong)
	if item.Weak {
		score += 8
	}
	if sig.due[key] {
		score += 5
	}
	if sig.today[key] {
		score++
	}
	if inBook[key] {
		score += inBookBonus
	}
	return MissionTarget{DigestItem: item, Due: sig.due[key], score: score}
}

func rankTargets(targets []MissionTarget) {
	sort.Slice(targets, func(i, j int) bool {
		a, b := targets[i], targets[j]
		if a.score != b.score {
			return a.score > b.score
		}
		return a.Key < b.Key
	})
}

// WeakWords ranks the learner's weak words for a scene built around them,
// whatever their topic: words marked weak or missed before, with due,
// today's and textbook words first, as MissionsFor ranks a scene's targets.
// A word that is neither weak nor missed never enters, so a learner with no
// misses gets none and the scene is not offered.
func (d *Digester) WeakWords(ctx context.Context, userID int64, now time.Time, inBook map[string]bool, limit int) []MissionTarget {
	sig := d.wordSignals(ctx, userID, now)
	var targets []MissionTarget
	for key := range d.words {
		if sig.marks[key] == domain.MarkKnown || (sig.marks[key] != domain.MarkWeak && sig.misses[key] == 0) {
			continue
		}
		targets = append(targets, d.target(sig, key, inBook))
	}
	rankTargets(targets)
	return targets[:min(limit, len(targets))]
}
