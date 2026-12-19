package practice

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// maxDigestItems bounds the digest so a heavy study day never bloats the
// conversation prompt; the rest are counted in Digest.Omitted.
const maxDigestItems = 40

// DigestItem is one item the learner answered today, merged across its drill
// directions.
type DigestItem struct {
	Kind study.ItemKind
	// Key is the item's progress key.
	Key string
	// Text is the item as the learner sees it: "食べる（たべる）" for words, "あ・ア" for kana.
	Text string
	// Meaning is the English gloss; empty for kana.
	Meaning string
	// Correct and Wrong count today's answers from the append-only history.
	// A repository without history falls back to the progress row's lifetime
	// totals, so older databases still produce a digest.
	Correct int
	Wrong   int
	// Learning reports a direction still in (re)learning steps. Recall right
	// after answering is ~100% for everything, so this is the "not yet
	// stuck" signal that today's rows can actually carry.
	Learning bool
	// Weak reports the learner's own weak mark.
	Weak bool
}

// Digest summarizes one learner's study for one local calendar day.
type Digest struct {
	// Day is the learner-local date, 'YYYY-MM-DD'.
	Day    string
	Streak int
	// Due is the number of drill rows due at the digest's time; see domain.DrillDue.
	Due int
	// ShadowDue is the number of shadowing sentences due at the digest's time.
	ShadowDue int
	// Items lists today's items, still-learning first and then most-missed, capped at maxDigestItems.
	Items []DigestItem
	// Omitted counts today's items cut by the cap.
	Omitted int
}

// Digester builds the daily Digest from a Scheduler and the item catalogs
// that turn progress keys back into displayable text.
type Digester struct {
	scheduler *Scheduler
	words     map[string]domain.Word
	kana      map[string]domain.Kana
}

// NewDigester builds a Digester resolving word-keyed kinds (vocab, verb,
// particle, cloze) against words and kana against kana.
func NewDigester(scheduler *Scheduler, words []domain.Word, kana []domain.Kana) *Digester {
	d := &Digester{
		scheduler: scheduler,
		words:     make(map[string]domain.Word, len(words)),
		kana:      make(map[string]domain.Kana, len(kana)),
	}
	for _, w := range words {
		d.words[w.ItemKey()] = w
	}
	for _, k := range kana {
		d.kana[k.ItemKey()] = k
	}
	return d
}

type digestKey struct {
	kind study.ItemKind
	key  string
}

// Today digests everything the learner answered since local midnight of now.
// Rows whose key no catalog resolves (stale progress after a data change) are skipped.
func (d *Digester) Today(ctx context.Context, userID int64, now time.Time) (Digest, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	digest := Digest{Day: midnight.Format(time.DateOnly)}

	streak, err := d.scheduler.Streak(ctx, userID, now)
	if err != nil {
		return Digest{}, fmt.Errorf("digest streak: %w", err)
	}
	digest.Streak = streak

	dueCounts, err := d.scheduler.DueCounts(ctx, userID, now)
	if err != nil {
		return Digest{}, fmt.Errorf("digest due counts: %w", err)
	}
	digest.Due = domain.DrillDue(dueCounts)
	digest.ShadowDue = dueCounts[domain.ItemShadow]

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
		// A store with answer history reports today's counts; otherwise keep
		// the legacy lifetime fallback.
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
	// TouchedSince's newest-first order is the tiebreak, so equal items keep a deterministic order.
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

// Describe returns an item as the learner sees it and its English gloss;
// ok is false when no catalog the Digester holds knows the key.
func (d *Digester) Describe(kind study.ItemKind, key string) (text, meaning string, ok bool) {
	if kind == domain.ItemKana {
		k, found := d.kana[key]
		if !found {
			return "", "", false
		}
		return k.Hiragana + "・" + k.Katakana, "", true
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
