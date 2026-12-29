package practice

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type MissionTopic struct {
	Words   string
	Pattern string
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

const inBookBonus = 6

func (d *Digester) Missions(ctx context.Context, userID int64, now time.Time) []Mission {
	return d.MissionsFor(ctx, userID, now, nil)
}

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
		topic := d.topics[scene.ID]
		m := Mission{ID: scene.ID, Pattern: topic.Pattern, Targets: []MissionTarget{}}
		for word := range strings.FieldsSeq(topic.Words) {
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
