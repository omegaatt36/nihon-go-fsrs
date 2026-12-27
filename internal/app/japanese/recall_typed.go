package japanese

import (
	"context"
	"log/slog"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const typedRecallStability = 14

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
