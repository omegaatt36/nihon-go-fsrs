package jpquiz

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type OnyomiQuestion struct {
	Rule    domain.OnyomiRule
	Kanji   domain.OnyomiKanji
	Options []string
}

func OnyomiRuleKeys() []string {
	keys := make([]string, len(domain.OnyomiRules))
	for i, r := range domain.OnyomiRules {
		keys[i] = r.ItemKey()
	}
	return keys
}

func OnyomiPicker(ctx context.Context, s *practice.Scheduler, userID int64, now time.Time) drill.PickFunc[domain.OnyomiRule] {
	return drill.PoolPicker[domain.OnyomiRule](ctx, s, userID, domain.ItemOnyomi, domain.OnyomiGuessDirection, now)
}

func GenerateOnyomi(pick drill.PickFunc[domain.OnyomiRule], studied map[string]bool) (OnyomiQuestion, bool, error) {
	i, err := pick(domain.OnyomiRules)
	if err != nil {
		return OnyomiQuestion{}, false, err
	}
	if i < 0 || i >= len(domain.OnyomiRules) {
		return OnyomiQuestion{}, false, nil
	}
	rule := domain.OnyomiRules[i]
	pool := rule.Kanji()
	if fresh := slices.DeleteFunc(slices.Clone(pool), func(k domain.OnyomiKanji) bool { return studied[k.Char] }); len(fresh) > 0 {
		pool = fresh
	}
	kanji := pool[rand.IntN(len(pool))]
	options := rule.Options(kanji)
	drill.ShuffleOptions(options)
	return OnyomiQuestion{Rule: rule, Kanji: kanji, Options: options}, true, nil
}

func StudiedKanji(ctx context.Context, s *practice.Scheduler, userID int64) (map[string]bool, error) {
	studied := make(map[string]bool)
	add := func(key string) {
		written, _, _ := strings.Cut(key, "\t")
		for _, r := range written {
			if char := string(r); domain.IsKanjiChar(char) {
				studied[char] = true
			}
		}
	}
	for _, kind := range []study.ItemKind{domain.ItemKanji, domain.ItemVocab, domain.ItemVerb, domain.ItemAdjective} {
		keys, err := s.IntroducedKeys(ctx, userID, kind)
		if err != nil {
			return nil, fmt.Errorf("load studied %s items: %w", kind, err)
		}
		for key := range keys {
			add(key)
		}
	}
	for key, mark := range s.MarksFor(ctx, userID) {
		if mark == domain.MarkKnown {
			add(key)
		}
	}
	return studied, nil
}
