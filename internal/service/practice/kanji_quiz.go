package practice

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// KanjiQuestion is one kanji prompt. KanjiRead asks for a reading of Item.Char;
// KanjiPick and KanjiWrite show Item's meaning and readings and ask for the
// character, as a choice or by hand.
type KanjiQuestion struct {
	Item      domain.Kanji
	Direction domain.KanjiDirection
	Set       domain.WordSet
	Prompt    string
	Answer    string
	// Options holds four choices; empty for KanjiWrite.
	Options []string
	// Accepted lists every answer scored correct: all readings for KanjiRead,
	// the character otherwise.
	Accepted []string
}

// KanjiQuiz builds kanji questions over a fixed kanji table.
type KanjiQuiz struct {
	kanji []domain.Kanji
	byKey map[string]domain.Kanji
}

// KanjiPickFunc selects, from the filtered pool, the index of the kanji to ask.
// Out of range means nothing eligible.
type KanjiPickFunc func(pool []domain.Kanji) int

// minKanjiPool is the fewest kanji with readings that still yields four choices.
const minKanjiPool = optionCount

// NewKanjiQuiz returns a quiz over the kanji that have a reading, or nil when
// fewer than four do.
func NewKanjiQuiz(kanji []domain.Kanji) *KanjiQuiz {
	q := &KanjiQuiz{byKey: make(map[string]domain.Kanji, len(kanji))}
	for _, k := range kanji {
		if !k.HasReading() || !domain.IsKanjiChar(k.Char) {
			continue
		}
		if _, dup := q.byKey[k.Char]; dup {
			continue
		}
		q.byKey[k.Char] = k
		q.kanji = append(q.kanji, k)
	}
	if len(q.kanji) < minKanjiPool {
		return nil
	}
	return q
}

// Find returns the kanji whose ItemKey is key.
func (q *KanjiQuiz) Find(key string) (domain.Kanji, bool) {
	k, ok := q.byKey[key]
	return k, ok
}

// Pool returns the kanji of set, in table order.
func (q *KanjiQuiz) Pool(set domain.WordSet) []domain.Kanji {
	out := make([]domain.Kanji, 0, len(q.kanji))
	for _, k := range q.kanji {
		if set.Matches(k.Level) {
			out = append(out, k)
		}
	}
	return out
}

// PoolKeys returns the ItemKeys of Pool(set).
func (q *KanjiQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.Pool(set)
	keys := make([]string, len(pool))
	for i, k := range pool {
		keys[i] = k.ItemKey()
	}
	return keys
}

// FocusKanjiPicker returns a KanjiPickFunc selecting the kanji whose ItemKey
// equals key, or -1 when the pool lacks it.
func FocusKanjiPicker(key string) KanjiPickFunc {
	return func(pool []domain.Kanji) int {
		for i, k := range pool {
			if k.ItemKey() == key {
				return i
			}
		}
		return -1
	}
}

// KanjiPicker returns a KanjiPickFunc asking the scheduler which kanji to quiz next in direction.
func (s *Scheduler) KanjiPicker(ctx context.Context, userID int64, direction domain.KanjiDirection, now time.Time) KanjiPickFunc {
	return func(pool []domain.Kanji) int {
		keys := make([]string, len(pool))
		for i, k := range pool {
			keys[i] = k.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemKanji, string(direction), keys, now))
	}
}

// Generate builds a question in direction for the kanji pick selects from
// set's pool; ok is false when pick selects nothing.
func (q *KanjiQuiz) Generate(direction domain.KanjiDirection, set domain.WordSet, pick KanjiPickFunc) (KanjiQuestion, bool) {
	direction = direction.Default()
	if !set.Valid() {
		set = domain.SetAllWords
	}
	pool := q.Pool(set)
	if pick == nil || len(pool) == 0 {
		return KanjiQuestion{}, false
	}
	i := pick(pool)
	if i < 0 || i >= len(pool) {
		return KanjiQuestion{}, false
	}
	item := pool[i]
	out := KanjiQuestion{Item: item, Direction: direction, Set: set}
	switch direction {
	case domain.KanjiRead:
		primary := item.PrimaryReadings()
		out.Prompt = item.Char
		out.Answer = primary[rand.IntN(len(primary))]
		out.Accepted = item.Readings()
		out.Options = append(q.readingDistractors(item, out.Answer), out.Answer)
		shuffleStrings(out.Options)
	default:
		out.Prompt = strings.Join(item.PrimaryReadings(), "・")
		out.Answer = item.Char
		out.Accepted = []string{item.Char}
		if direction == domain.KanjiPick {
			out.Options = append(q.charDistractors(item), item.Char)
			shuffleStrings(out.Options)
		}
	}
	return out, true
}

// readingDistractors returns three readings of other kanji that sound unlike
// any reading of item: same kind (on or kun) and length as answer first.
func (q *KanjiQuiz) readingDistractors(item domain.Kanji, answer string) []string {
	taken := make(map[string]bool)
	for _, r := range item.Readings() {
		taken[domain.KanjiReadingStem(r)] = true
		taken[domain.KanjiReadingSound(r)] = true
	}
	wantOn := slices.Contains(item.OnReadings(), answer)
	wantLen := utf8.RuneCountInString(domain.KanjiReadingSound(answer))

	var near, sameKind, rest []string
	for _, k := range q.kanji {
		if k.Char == item.Char {
			continue
		}
		on, kun := k.OnReadings(), k.KunReadings()
		for _, r := range on {
			sortReading(r, wantOn, wantLen, &near, &sameKind, &rest)
		}
		for _, r := range kun {
			sortReading(r, !wantOn, wantLen, &near, &sameKind, &rest)
		}
	}
	out := make([]string, 0, distractorCount)
	for _, group := range [][]string{near, sameKind, rest} {
		rand.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
		for _, r := range group {
			if len(out) == distractorCount {
				return out
			}
			stem, sound := domain.KanjiReadingStem(r), domain.KanjiReadingSound(r)
			if taken[stem] || taken[sound] {
				continue
			}
			taken[stem], taken[sound] = true, true
			out = append(out, r)
		}
	}
	return out
}

func sortReading(r string, sameKind bool, wantLen int, near, kind, rest *[]string) {
	switch {
	case sameKind && utf8.RuneCountInString(domain.KanjiReadingSound(r)) == wantLen:
		*near = append(*near, r)
	case sameKind:
		*kind = append(*kind, r)
	default:
		*rest = append(*rest, r)
	}
}

// charDistractors returns three other kanji, preferring ones of the same level
// and a similar stroke count, which look more alike to a beginner.
func (q *KanjiQuiz) charDistractors(item domain.Kanji) []string {
	var near, rest []string
	for _, k := range q.kanji {
		if k.Char == item.Char {
			continue
		}
		diff := k.Strokes - item.Strokes
		if k.Level == item.Level && diff >= -2 && diff <= 2 {
			near = append(near, k.Char)
		} else {
			rest = append(rest, k.Char)
		}
	}
	out := make([]string, 0, distractorCount)
	for _, group := range [][]string{near, rest} {
		rand.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
		for _, c := range group {
			if len(out) == distractorCount {
				return out
			}
			out = append(out, c)
		}
	}
	return out
}
