package practice

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const maxDigestItems = 40

type DigestItem struct {
	Kind     study.ItemKind
	Key      string
	Text     string
	Meaning  string
	Correct  int
	Wrong    int
	Learning bool
	Weak     bool
}

type Digest struct {
	Day       string
	Streak    int
	Due       int
	ShadowDue int
	Items     []DigestItem
	Omitted   int
}

type Digester struct {
	scheduler *Scheduler
	words     map[string]domain.Word
	describe  Describe
	topics    map[string]MissionTopic
}

type Describe func(kind study.ItemKind, key string) (text string, ok bool)

func NewDigester(scheduler *Scheduler, words []domain.Word, describe Describe, topics map[string]MissionTopic) *Digester {
	d := &Digester{
		scheduler: scheduler,
		words:     make(map[string]domain.Word, len(words)),
		describe:  describe,
		topics:    topics,
	}
	for _, w := range words {
		d.words[w.ItemKey()] = w
	}
	return d
}

type digestKey struct {
	kind study.ItemKind
	key  string
}

func (d *Digester) Today(ctx context.Context, userID int64, now time.Time, due map[study.ItemKind]int) (Digest, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	digest := Digest{Day: midnight.Format(time.DateOnly), Due: drill.Due(due), ShadowDue: due[domain.ItemShadow]}

	streak, err := d.scheduler.Streak(ctx, userID, now)
	if err != nil {
		return Digest{}, fmt.Errorf("digest streak: %w", err)
	}
	digest.Streak = streak

	rows, err := d.scheduler.TouchedSince(ctx, userID, midnight)
	if err != nil {
		return Digest{}, fmt.Errorf("digest touched rows: %w", err)
	}
	answers, err := d.scheduler.AnswersSince(ctx, userID, midnight)
	if err != nil {
		return Digest{}, fmt.Errorf("digest answer history: %w", err)
	}
	marks := d.scheduler.MarksFor(ctx, userID)

	merged := make(map[digestKey]*DigestItem)
	var order []digestKey
	for _, p := range rows {
		text, meaning, ok := d.Describe(p.ItemKind, p.ItemKey)
		if !ok {
			continue
		}
		k := digestKey{p.ItemKind, p.ItemKey}
		item, seen := merged[k]
		if !seen {
			item = &DigestItem{
				Kind:    p.ItemKind,
				Key:     p.ItemKey,
				Text:    text,
				Meaning: meaning,
				Weak:    marks[p.ItemKey] == domain.MarkWeak,
			}
			merged[k] = item
			order = append(order, k)
		}
		if len(answers) == 0 {
			item.Correct += p.Correct
			item.Wrong += p.Wrong
		}
		item.Learning = item.Learning || !p.InReview()
	}
	if len(answers) > 0 {
		for _, a := range answers {
			item, ok := merged[digestKey{a.ItemKind, a.ItemKey}]
			if !ok {
				continue
			}
			if a.Correct {
				item.Correct++
			} else {
				item.Wrong++
			}
		}
	}

	items := make([]DigestItem, 0, len(order))
	for _, k := range order {
		items = append(items, *merged[k])
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Learning != items[j].Learning {
			return items[i].Learning
		}
		return items[i].Wrong > items[j].Wrong
	})
	if len(items) > maxDigestItems {
		digest.Omitted = len(items) - maxDigestItems
		items = items[:maxDigestItems]
	}
	digest.Items = items
	return digest, nil
}

func (d *Digester) Describe(kind study.ItemKind, key string) (text, meaning string, ok bool) {
	if d.describe != nil {
		if text, ok := d.describe(kind, key); ok {
			return text, "", true
		}
	}
	w, found := d.words[key]
	if !found {
		return "", "", false
	}
	if w.Kanji == w.Kana {
		return w.Kana, w.English, true
	}
	return w.Kanji + "（" + w.Kana + "）", w.English, true
}
