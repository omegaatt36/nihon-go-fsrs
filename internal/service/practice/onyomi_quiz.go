package practice

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// OnyomiQuestion asks a rule with one of its kanji.
type OnyomiQuestion struct {
	Rule  domain.OnyomiRule
	Kanji domain.OnyomiKanji
	// Options are in random order; Kanji.On[0] is the right one.
	Options []string
}

// OnyomiRuleKeys returns the ItemKey of every rule.
func OnyomiRuleKeys() []string {
	keys := make([]string, len(domain.OnyomiRules))
	for i, r := range domain.OnyomiRules {
		keys[i] = r.ItemKey()
	}
	return keys
}

// OnyomiPicker returns a PickFunc asking the scheduler which rule to quiz next.
func (s *Scheduler) OnyomiPicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.OnyomiRule] {
	return poolPicker[domain.OnyomiRule](ctx, s, userID, domain.ItemOnyomi, domain.OnyomiGuessDirection, now)
}

// GenerateOnyomi asks the rule pick selects with a kanji studied does not
// hold, so that knowing the rule is the only way to the answer. Once every
// kanji of the rule is studied it asks any of them. ok is false when pick
// selects nothing.
func GenerateOnyomi(pick PickFunc[domain.OnyomiRule], studied map[string]bool) (OnyomiQuestion, bool, error) {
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
	shuffleStrings(options)
	return OnyomiQuestion{Rule: rule, Kanji: kanji, Options: options}, true, nil
}

// StudiedKanji returns the kanji the learner has met in the kanji drill or in
// a word: one a drill has introduced, or one they marked as known.
func (s *Scheduler) StudiedKanji(ctx context.Context, userID int64) (map[string]bool, error) {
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
