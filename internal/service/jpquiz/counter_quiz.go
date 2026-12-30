package jpquiz

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type CounterQuestion struct {
	Item    domain.CounterItem
	Prompt  string
	Answer  string
	Options []string
}

func CounterPicker(ctx context.Context, s *practice.Scheduler, userID int64, now time.Time) drill.PickFunc[domain.CounterItem] {
	return drill.PoolPicker[domain.CounterItem](ctx, s, userID, domain.ItemCounter, domain.CounterRead, now)
}

func CounterPool(group domain.CounterGroup) []domain.CounterItem {
	out := make([]domain.CounterItem, 0, len(domain.CounterItems))
	for _, c := range domain.CounterItems {
		if group.Matches(c.Group) {
			out = append(out, c)
		}
	}
	return out
}

func CounterPoolKeys(group domain.CounterGroup) []string {
	pool := CounterPool(group)
	keys := make([]string, len(pool))
	for i, c := range pool {
		keys[i] = c.ItemKey()
	}
	return keys
}

func GenerateCounter(group domain.CounterGroup, pick drill.PickFunc[domain.CounterItem]) (CounterQuestion, bool, error) {
	pool := CounterPool(group)
	if pick == nil {
		return CounterQuestion{}, false, nil
	}
	i, err := pick(pool)
	if err != nil {
		return CounterQuestion{}, false, err
	}
	if i < 0 || i >= len(pool) {
		return CounterQuestion{}, false, nil
	}
	item := pool[i]
	options := append(counterDistractors(item), item.Readings[0])
	drill.ShuffleOptions(options)
	return CounterQuestion{
		Item:    item,
		Prompt:  item.Written,
		Answer:  item.Readings[0],
		Options: options,
	}, true, nil
}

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

func counterDistractors(item domain.CounterItem) []string {
	used := make(map[string]bool, len(item.Readings)+drill.DistractorCount)
	for _, r := range item.Readings {
		used[r] = true
	}
	out := make([]string, 0, drill.DistractorCount)
	take := func(candidates []string) bool {
		rand.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
		for _, c := range candidates {
			if len(out) >= drill.DistractorCount {
				break
			}
			if c == "" || used[c] {
				continue
			}
			used[c] = true
			out = append(out, c)
		}
		return len(out) >= drill.DistractorCount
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

func sokuonFits(to, after string) bool {
	if !strings.HasSuffix(to, "っ") {
		return true
	}
	for _, r := range after {
		return strings.ContainsRune("かきくけこさしすせそたちつてとぱぴぷぺぽ", r)
	}
	return false
}
