package practice

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// CounterQuestion asks for the reading of a written number: 3本 → さんぼん.
type CounterQuestion struct {
	Item   domain.CounterItem
	Prompt string
	// Answer is the taught reading; Item.Readings lists every accepted one.
	Answer  string
	Options []string
}

// CounterPickFunc selects, from the filtered pool, the index of the item to ask.
// Out of range means nothing eligible.
type CounterPickFunc func(pool []domain.CounterItem) int

// FocusCounterPicker returns a CounterPickFunc selecting the item whose ItemKey
// equals key, or -1 when the pool lacks it. Used by retry links and the due queue.
func FocusCounterPicker(key string) CounterPickFunc {
	return func(pool []domain.CounterItem) int {
		for i, c := range pool {
			if c.ItemKey() == key {
				return i
			}
		}
		return -1
	}
}

// CounterPicker returns a CounterPickFunc asking the scheduler which item to quiz next.
func (s *Scheduler) CounterPicker(ctx context.Context, userID int64, now time.Time) CounterPickFunc {
	return func(pool []domain.CounterItem) int {
		keys := make([]string, len(pool))
		for i, c := range pool {
			keys[i] = c.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemCounter, domain.CounterRead, keys, now))
	}
}

// CounterPool returns the items of group, in table order.
func CounterPool(group domain.CounterGroup) []domain.CounterItem {
	out := make([]domain.CounterItem, 0, len(domain.CounterItems))
	for _, c := range domain.CounterItems {
		if group.Matches(c.Group) {
			out = append(out, c)
		}
	}
	return out
}

// CounterPoolKeys returns the ItemKeys of CounterPool(group).
func CounterPoolKeys(group domain.CounterGroup) []string {
	pool := CounterPool(group)
	keys := make([]string, len(pool))
	for i, c := range pool {
		keys[i] = c.ItemKey()
	}
	return keys
}

// GenerateCounter builds a four-choice question for the item pick selects
// from group's pool; ok is false when pick selects nothing.
func GenerateCounter(group domain.CounterGroup, pick CounterPickFunc) (CounterQuestion, bool) {
	pool := CounterPool(group)
	if pick == nil {
		return CounterQuestion{}, false
	}
	i := pick(pool)
	if i < 0 || i >= len(pool) {
		return CounterQuestion{}, false
	}
	item := pool[i]
	options := append(counterDistractors(item), item.Readings[0])
	shuffleStrings(options)
	return CounterQuestion{
		Item:    item,
		Prompt:  item.Written,
		Answer:  item.Readings[0],
		Options: options,
	}, true
}

// counterSwaps are the sound changes learners mix up. Each group's spellings
// are swapped for one another to build wrong readings.
var counterSwaps = [][]string{
	{"ひゃく", "びゃく", "ぴゃく"},
	{"せん", "ぜん"},
	{"ぽん", "ほん", "ぼん"},
	{"ぱい", "はい", "ばい"},
	{"ぴき", "ひき", "びき"},
	{"ぷん", "ふん"},
	{"かい", "がい"},
	{"さつ", "ざつ"},
	{"さい", "ざい"},
	{"だい", "たい"},
	{"まい", "ばい"},
	{"にん", "じん"},
	{"とう", "どう"},
	{"いっ", "いち"},
	{"ろっ", "ろく"},
	{"はっ", "はち"},
	{"じゅっ", "じゅう"},
	{"よん", "よ", "し"},
	{"なな", "しち"},
	{"きゅう", "く"},
	{"なん", "なに"},
}

// counterDistractors returns three wrong readings for item: its listed
// mix-ups first, then one sound change away, then two, then readings of other
// items of the same counter or group, so the choices stay close to the answer.
func counterDistractors(item domain.CounterItem) []string {
	used := make(map[string]bool, len(item.Readings)+distractorCount)
	for _, r := range item.Readings {
		used[r] = true
	}
	out := make([]string, 0, distractorCount)
	take := func(candidates []string) bool {
		rand.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
		for _, c := range candidates {
			if len(out) >= distractorCount {
				break
			}
			if c == "" || used[c] {
				continue
			}
			used[c] = true
			out = append(out, c)
		}
		return len(out) >= distractorCount
	}

	if take(append([]string(nil), item.Wrong...)) {
		return out
	}
	near := soundVariants(item.Readings[0])
	if take(near) {
		return out
	}
	var far []string
	for _, v := range near {
		far = append(far, soundVariants(v)...)
	}
	if take(far) {
		return out
	}
	var same, rest []string
	for _, c := range domain.CounterItems {
		if c.Written == item.Written {
			continue
		}
		switch {
		case item.Counter != "" && c.Counter == item.Counter:
			same = append(same, c.Readings[0])
		case c.Group == item.Group:
			rest = append(rest, c.Readings[0])
		}
	}
	if take(same) {
		return out
	}
	take(rest)
	return out
}

// soundVariants returns every reading one swap from reading.
func soundVariants(reading string) []string {
	var out []string
	for _, group := range counterSwaps {
		for _, from := range group {
			for at := 0; ; {
				i := strings.Index(reading[at:], from)
				if i < 0 {
					break
				}
				i += at
				at = i + len(from)
				if !swapStartsHere(reading, i, from) {
					continue
				}
				for _, to := range group {
					if to == from || !sokuonFits(to, reading[at:]) {
						continue
					}
					out = append(out, reading[:i]+to+reading[at:])
				}
			}
		}
	}
	return out
}

// swapStartsHere reports whether from, found at i, is a whole spelling there:
// not the start of a longer spelling (よ in よん, し in しち), and, for a
// one-kana spelling, standing where a digit's reading does, at the start or
// after じゅう, so the く of ひゃく is never taken for 9.
func swapStartsHere(reading string, i int, from string) bool {
	for _, group := range counterSwaps {
		for _, other := range group {
			if len(other) > len(from) && strings.HasPrefix(reading[i:], other) {
				return false
			}
		}
	}
	if len([]rune(from)) > 1 {
		return true
	}
	return i == 0 || strings.HasSuffix(reading[:i], "じゅう")
}

// sokuonFits keeps a swap that ends in っ only where a k, s, t or p sound follows,
// the only places a doubled consonant can sit.
func sokuonFits(to, after string) bool {
	if !strings.HasSuffix(to, "っ") {
		return true
	}
	for _, r := range after {
		return strings.ContainsRune("かきくけこさしすせそたちつてとぱぴぷぺぽ", r)
	}
	return false
}
