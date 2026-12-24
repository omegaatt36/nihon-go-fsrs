package japanese

import (
	"context"
	"log/slog"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// typedRecallStability is how stable, in days, a word's reading card must be
// before its reviews are typed rather than picked. Picking among four readings
// lets recognising a word pass for recalling it; a card that has held for two
// weeks is ready to be asked without the options.
const typedRecallStability = 14

// recallTyped reports whether a question on the word's reading should be
// typed: kanji to reading takes a kana answer typed as romaji, and the
// learner's card for it is in review and stable. Meaning to word is left out,
// as its answer needs a Japanese keyboard. A failed read keeps the learner's
// own input choice.
func (d vocabDrill) recallTyped(ctx context.Context, userID int64, direction domain.WordDirection, key string) bool {
	if direction != domain.WordKanjiReading {
		return false
	}
	rows, err := d.Scheduler().ItemProgress(ctx, userID, domain.ItemVocab, key)
	if err != nil {
		slog.WarnContext(ctx, "item progress read failed; asking with options", "error", err)
		return false
	}
	for _, p := range rows {
		if p.Direction == string(direction) && p.State == fsrs.Review && p.Stability >= typedRecallStability {
			return true
		}
	}
	return false
}
