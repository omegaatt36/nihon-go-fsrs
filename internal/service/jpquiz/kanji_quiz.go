package jpquiz

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type KanjiQuestion struct {
	Item      domain.Kanji
	Direction domain.KanjiDirection
	Set       domain.WordSet
	Prompt    string
	Answer    string
	Options   []string
	Accepted  []string
}

type KanjiQuiz struct {
	kanji []domain.Kanji
	byKey map[string]domain.Kanji
}

const minKanjiPool = drill.OptionCount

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

func (q *KanjiQuiz) Find(key string) (domain.Kanji, bool) {
	k, ok := q.byKey[key]
	return k, ok
}

func (q *KanjiQuiz) Pool(set domain.WordSet) []domain.Kanji {
	out := make([]domain.Kanji, 0, len(q.kanji))
	for _, k := range q.kanji {
		if set.Matches(k.Level) {
			out = append(out, k)
		}
	}
	return out
}

func (q *KanjiQuiz) PoolKeys(set domain.WordSet) []string {
	pool := q.Pool(set)
	keys := make([]string, len(pool))
	for i, k := range pool {
		keys[i] = k.ItemKey()
	}
	return keys
}

func KanjiPicker(ctx context.Context, s *practice.Scheduler, userID int64, direction domain.KanjiDirection, now time.Time) drill.PickFunc[domain.Kanji] {
	return drill.PoolPicker[domain.Kanji](ctx, s, userID, domain.ItemKanji, string(direction), now)
}

func (q *KanjiQuiz) Generate(direction domain.KanjiDirection, set domain.WordSet, pick drill.PickFunc[domain.Kanji]) (KanjiQuestion, bool, error) {
	direction = direction.Default()
	if !set.Valid() {
		set = domain.SetAllWords
	}
	pool := q.Pool(set)
	if pick == nil || len(pool) == 0 {
		return KanjiQuestion{}, false, nil
	}
	i, err := pick(pool)
	if err != nil {
		return KanjiQuestion{}, false, err
	}
	if i < 0 || i >= len(pool) {
		return KanjiQuestion{}, false, nil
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
		drill.ShuffleOptions(out.Options)
	default:
		out.Prompt = strings.Join(item.PrimaryReadings(), "・")
		out.Answer = item.Char
		out.Accepted = []string{item.Char}
		if direction == domain.KanjiPick {
			out.Options = append(q.charDistractors(item), item.Char)
			drill.ShuffleOptions(out.Options)
		}
	}
	return out, true, nil
}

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
	out := make([]string, 0, drill.DistractorCount)
	for _, group := range [][]string{near, sameKind, rest} {
		rand.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
		for _, r := range group {
			if len(out) == drill.DistractorCount {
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
	out := make([]string, 0, drill.DistractorCount)
	for _, group := range [][]string{near, rest} {
		rand.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
		for _, c := range group {
			if len(out) == drill.DistractorCount {
				return out
			}
			out = append(out, c)
		}
	}
	return out
}
