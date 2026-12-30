package practice

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// MissionTopic lists the words that fit a scene, separated by spaces, and a pattern to use.
type MissionTopic struct {
	Words   string
	Pattern string
}

type MissionTarget struct {
	DigestItem
	Due   bool
	score int
}

// Mission is a role-play scene with words the learner should practise in it.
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

// MissionsFor ranks the scenes by how much their words need practice. Words in inBook count more.
func (d *Digester) MissionsFor(ctx context.Context, userID int64, now time.Time, inBook map[string]bool) []Mission {
	sig := d.wordSignals(ctx, userID, now)
	byWord := map[string][]string{}
	for key, w := range d.words {
		if sig.marks[key] != study.MarkKnown {
			byWord[w.Spelling] = append(byWord[w.Spelling], key)
		}
	}
	scenes := d.o.Scenes
	plans := make([]Mission, 0, len(scenes))
	for i := range scenes {
		scene := scenes[(i+now.YearDay()-1)%len(scenes)]
		topic := d.o.Topics[scene]
		m := Mission{ID: scene, Pattern: topic.Pattern, Targets: []MissionTarget{}}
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
		for _, dir := range d.o.WordDirections {
			rows, err := d.scheduler.repo.Due(ctx, userID, d.o.WordKind, dir, now, 200)
			if err != nil {
				continue
			}
			for _, row := range rows {
				sig.due[row.ItemKey] = true
			}
		}
	}
	if rows, err := d.scheduler.MostMissed(ctx, userID, d.o.WordKind, 200); err == nil {
		for _, row := range rows {
			sig.misses[row.ItemKey] = max(sig.misses[row.ItemKey], row.Wrong)
		}
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if rows, err := d.scheduler.TouchedSince(ctx, userID, midnight); err == nil {
		for _, row := range rows {
			if row.ItemKind == d.o.WordKind {
				sig.today[row.ItemKey] = true
				sig.misses[row.ItemKey] = max(sig.misses[row.ItemKey], row.Wrong)
			}
		}
	}
	return sig
}

func (d *Digester) target(sig wordSignals, key string, inBook map[string]bool) MissionTarget {
	text, meaning, _ := d.Describe(d.o.WordKind, key)
	item := DigestItem{Key: key, Kind: d.o.WordKind, Text: text, Meaning: meaning, Wrong: sig.misses[key], Weak: sig.marks[key] == study.MarkWeak}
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

// WeakWords ranks the words marked weak or missed, whatever scene they fit.
func (d *Digester) WeakWords(ctx context.Context, userID int64, now time.Time, inBook map[string]bool, limit int) []MissionTarget {
	sig := d.wordSignals(ctx, userID, now)
	var targets []MissionTarget
	for key := range d.words {
		if sig.marks[key] == study.MarkKnown || (sig.marks[key] != study.MarkWeak && sig.misses[key] == 0) {
			continue
		}
		targets = append(targets, d.target(sig, key, inBook))
	}
	rankTargets(targets)
	return targets[:min(limit, len(targets))]
}
