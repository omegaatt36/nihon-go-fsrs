package webapp

import (
	"context"
	"log/slog"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// sentenceRuby gives a correct Japanese sentence the dictionary readings of
// its kanji words; nil when it has none or the dictionary fails to load, so
// the sentence shows plainly.
func (h *Handler) sentenceRuby(ctx context.Context, text string) []domain.RubySegment {
	segs, err := h.reading.Ruby(text)
	if err != nil {
		slog.WarnContext(ctx, "failed to add readings to an answer", "error", err)
		return nil
	}
	if !slices.ContainsFunc(segs, func(s domain.RubySegment) bool { return s.Reading != "" }) {
		return nil
	}
	return segs
}
